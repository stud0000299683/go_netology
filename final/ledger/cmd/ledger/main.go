// Сервис Ledger хранит траты и бюджеты и считает отчёты.
// Снаружи к нему ходит только Gateway.
package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"ledger/internal/app"
	"ledger/internal/grpcserver"
	ledgerv1 "ledger/ledger/v1"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc, closeFn, err := app.New(ctx)
	if err != nil {
		log.Fatalf("сервис Ledger не запущен: %v", err)
	}
	defer closeFn()

	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}
	addr := net.JoinHostPort("0.0.0.0", port)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("прослушивание %s: %v", addr, err)
	}

	server := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.UserIDInterceptor))
	ledgerv1.RegisterLedgerServiceServer(server, grpcserver.New(svc))

	go func() {
		<-ctx.Done()
		log.Println("остановка Ledger")
		server.GracefulStop()
	}()

	log.Printf("gRPC Ledger слушает %s", addr)
	if err := server.Serve(lis); err != nil {
		log.Fatalf("gRPC Ledger: %v", err)
	}
}
