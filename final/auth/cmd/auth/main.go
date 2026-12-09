// Сервис Auth регистрирует пользователей и выдаёт JWT.
// gRPC-порт доступен внутри сети Compose, снаружи его открывает только Gateway.
package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	authv1 "auth/auth/v1"
	"auth/internal/app"
	"auth/internal/grpcserver"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc, closeFn, err := app.New(ctx)
	if err != nil {
		log.Fatalf("сервис Auth не запущен: %v", err)
	}
	defer closeFn()

	port := os.Getenv("AUTH_PORT")
	if port == "" {
		port = "50052"
	}
	addr := net.JoinHostPort("0.0.0.0", port)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("прослушивание %s: %v", addr, err)
	}

	server := grpc.NewServer()
	authv1.RegisterAuthServiceServer(server, grpcserver.New(svc))

	go func() {
		<-ctx.Done()
		log.Println("остановка Auth")
		server.GracefulStop()
	}()

	log.Printf("gRPC Auth слушает %s", addr)
	if err := server.Serve(lis); err != nil {
		log.Fatalf("gRPC Auth: %v", err)
	}
}
