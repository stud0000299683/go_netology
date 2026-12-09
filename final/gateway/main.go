// Gateway принимает HTTP от Google Таблиц, проверяет JWT и вызывает Auth и Ledger по gRPC.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gateway/internal/api"
	"gateway/internal/authclient"
	"gateway/internal/ledgerclient"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		log.Fatal("JWT_SECRET пуст")
	}
	authAddr := envOr("AUTH_ADDR", "localhost:50052")
	ledgerAddr := envOr("LEDGER_ADDR", "localhost:50051")
	if err := waitTCP(authAddr); err != nil {
		log.Fatalf("сервис Auth недоступен: %v", err)
	}
	if err := waitTCP(ledgerAddr); err != nil {
		log.Fatalf("сервис Ledger недоступен: %v", err)
	}

	authClient, err := authclient.Dial(authAddr)
	if err != nil {
		log.Fatalf("сервис Gateway не запущен: %v", err)
	}
	defer authClient.Close()
	ledgerClient, err := ledgerclient.Dial(ledgerAddr)
	if err != nil {
		log.Fatalf("сервис Gateway не запущен: %v", err)
	}
	defer ledgerClient.Close()
	log.Printf("Gateway подключён к Auth %s и Ledger %s", authAddr, ledgerAddr)

	timeout := api.DefaultRequestTimeout
	if raw := os.Getenv("REQUEST_TIMEOUT"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			log.Fatalf("REQUEST_TIMEOUT=%q: нужна положительная длительность, например 10s", raw)
		}
		timeout = parsed
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           api.Logging(api.WithTimeout(timeout)(api.New(authClient, ledgerClient, secret).Handler())),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	log.Printf("Gateway слушает %s, таймаут запроса %s", server.Addr, timeout)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// waitTCP ждёт, пока соседний сервис откроет порт. Миграции при старте занимают пару секунд.
func waitTCP(addr string) error {
	deadline := time.Now().Add(30 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		last = err
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("%s: %w", addr, last)
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
