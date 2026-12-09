// Пакет ledgerclient — gRPC-клиент Ledger для HTTP-слоя Gateway.
package ledgerclient

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"gateway/internal/userid"
	ledgerv1 "gateway/ledger/v1"
)

// Client вызывает LedgerService и подставляет id пользователя в метаданные.
type Client struct {
	conn *grpc.ClientConn
	api  ledgerv1.LedgerServiceClient
}

// Dial создаёт клиент по адресу host:port.
// Схема passthrough заставляет gRPC набирать адрес через обычный net.Dial:
// встроенный dns-резолвер клиента не получает ответ от DNS Docker.
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(dialTarget(addr), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("gRPC-клиент Ledger %s: %w", addr, err)
	}
	return &Client{conn: conn, api: ledgerv1.NewLedgerServiceClient(conn)}, nil
}

// Close закрывает соединение.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// AddTransaction создаёт расход.
func (c *Client) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.AddTransaction(ctx, req)
}

// ListTransactions возвращает расходы.
func (c *Client) ListTransactions(ctx context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.ListTransactions(ctx, req)
}

// SetBudget создаёт или обновляет бюджет.
func (c *Client) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.SetBudget(ctx, req)
}

// ListBudgets возвращает бюджеты.
func (c *Client) ListBudgets(ctx context.Context) (*ledgerv1.ListBudgetsResponse, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.ListBudgets(ctx, &ledgerv1.ListBudgetsRequest{})
}

// GetReport возвращает сводку за период.
func (c *Client) GetReport(ctx context.Context, req *ledgerv1.ReportRequest) (*ledgerv1.Report, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.GetReport(ctx, req)
}

// ImportCSV отправляет содержимое файла.
func (c *Client) ImportCSV(ctx context.Context, content []byte) (*ledgerv1.ImportSummary, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.ImportCSV(ctx, &ledgerv1.ImportCSVRequest{Content: content})
}

// ExportCSV забирает файл с тратами.
func (c *Client) ExportCSV(ctx context.Context, req *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error) {
	ctx, err := withUser(ctx)
	if err != nil {
		return nil, err
	}
	return c.api.ExportCSV(ctx, req)
}

func withUser(ctx context.Context) (context.Context, error) {
	id, ok := userid.From(ctx)
	if !ok {
		return ctx, status.Error(codes.Unauthenticated, "нет пользователя")
	}
	return metadata.AppendToOutgoingContext(ctx, "x-user-id", strconv.FormatInt(id, 10)), nil
}

func dialTarget(addr string) string {
	if strings.Contains(addr, "://") {
		return addr
	}
	return "passthrough:///" + addr
}
