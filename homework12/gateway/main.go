package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"gateway/internal/api"
	"gateway/internal/ledgerclient"
)

func main() {
	ledgerAddr := os.Getenv("LEDGER_ADDR")
	if ledgerAddr == "" {
		ledgerAddr = "localhost:50051"
	}
	client, err := ledgerclient.Dial(ledgerAddr)
	if err != nil {
		log.Fatalf("сервис Gateway не запущен: %v", err)
	}
	defer client.Close()
	log.Printf("Gateway подключён к Ledger, LEDGER_ADDR=%s", ledgerAddr)

	timeout := api.DefaultRequestTimeout
	if value := os.Getenv("REQUEST_TIMEOUT"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			log.Fatalf("REQUEST_TIMEOUT=%q: нужна положительная длительность, например 2s", value)
		}
		timeout = parsed
	}

	mux := http.NewServeMux()
	api.New(client).Register(mux)

	addr := ":8080"
	log.Printf("сервис Gateway запущен на %s, таймаут запроса %s", addr, timeout)
	handler := api.Logging(api.WithTimeout(timeout)(mux))
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
