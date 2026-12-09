// Пакет authclient — gRPC-клиент сервиса Auth.
package authclient

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	authv1 "gateway/auth/v1"
)

// Client вызывает AuthService.
type Client struct {
	conn *grpc.ClientConn
	api  authv1.AuthServiceClient
}

// Dial создаёт клиент по адресу host:port.
// Схема passthrough заставляет gRPC набирать адрес через обычный net.Dial:
// встроенный dns-резолвер клиента не получает ответ от DNS Docker.
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(dialTarget(addr), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("gRPC-клиент Auth %s: %w", addr, err)
	}
	return &Client{conn: conn, api: authv1.NewAuthServiceClient(conn)}, nil
}

// Close закрывает соединение.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// Register создаёт пользователя и возвращает JWT.
func (c *Client) Register(ctx context.Context, email, password string) (string, error) {
	resp, err := c.api.Register(ctx, &authv1.Credentials{Email: email, Password: password})
	if err != nil {
		return "", err
	}
	return resp.GetToken(), nil
}

// Login проверяет пароль и возвращает JWT.
func (c *Client) Login(ctx context.Context, email, password string) (string, error) {
	resp, err := c.api.Login(ctx, &authv1.Credentials{Email: email, Password: password})
	if err != nil {
		return "", err
	}
	return resp.GetToken(), nil
}

func dialTarget(addr string) string {
	if strings.Contains(addr, "://") {
		return addr
	}
	return "passthrough:///" + addr
}
