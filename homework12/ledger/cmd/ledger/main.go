package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"ledger"
	"ledger/internal/grpcserver"
	ledgerv1 "ledger/ledger/v1"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc, closeFn, err := ledger.New(ctx)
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

	grpcServer := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(grpcServer, grpcserver.New(svc))

	go func() {
		<-ctx.Done()
		log.Println("остановка gRPC-сервера")
		grpcServer.GracefulStop()
	}()

	log.Printf("gRPC-сервер слушает %s", addr)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("gRPC-сервер: %v", err)
	}
	log.Println("сервис Ledger остановлен")
}
