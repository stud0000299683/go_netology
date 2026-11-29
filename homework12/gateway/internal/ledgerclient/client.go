// Пакет ledgerclient — gRPC-клиент Ledger для HTTP-слоя Gateway.
package ledgerclient

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"

	ledgerv1 "gateway/ledger/v1"
)

// Client вызывает LedgerService. Соединение устанавливается лениво, при первом RPC.
type Client struct {
	conn *grpc.ClientConn
	api  ledgerv1.LedgerServiceClient
}

// Dial создаёт клиент по адресу вида host:port.
// Схема passthrough заставляет gRPC набирать адрес через обычный net.Dial.
// Встроенный dns-резолвер клиента не получает ответ от DNS Docker и держит вызов до таймаута.
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(dialTarget(addr), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("gRPC-клиент %s: %w", addr, err)
	}
	return &Client{conn: conn, api: ledgerv1.NewLedgerServiceClient(conn)}, nil
}

func dialTarget(addr string) string {
	if strings.Contains(addr, "://") {
		return addr
	}
	return "passthrough:///" + addr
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
	return c.api.AddTransaction(ctx, req)
}

// ListTransactions возвращает расходы.
func (c *Client) ListTransactions(ctx context.Context) (*ledgerv1.ListTransactionsResponse, error) {
	return c.api.ListTransactions(ctx, &emptypb.Empty{})
}

// SetBudget создаёт или обновляет бюджет.
func (c *Client) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	return c.api.SetBudget(ctx, req)
}

// ListBudgets возвращает бюджеты.
func (c *Client) ListBudgets(ctx context.Context) (*ledgerv1.ListBudgetsResponse, error) {
	return c.api.ListBudgets(ctx, &emptypb.Empty{})
}

// GetReportSummary возвращает суммы по категориям.
func (c *Client) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	return c.api.GetReportSummary(ctx, req)
}
