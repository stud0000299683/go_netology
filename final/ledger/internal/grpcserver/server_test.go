package grpcserver

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"ledger/internal/domain"
	"ledger/internal/userid"
)

func TestUserIDInterceptor(t *testing.T) {
	_, err := UserIDInterceptor(context.Background(), nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, req any) (any, error) {
		t.Fatal("обработчик не должен быть вызван")
		return nil, nil
	})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("код = %s", status.Code(err))
	}

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "15"))
	got, err := UserIDInterceptor(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, req any) (any, error) {
		id, ok := userid.From(ctx)
		if !ok || id != 15 {
			t.Fatalf("id = %d ok = %v", id, ok)
		}
		return "ok", nil
	})
	if err != nil || got != "ok" {
		t.Fatalf("результат = %v, ошибка = %v", got, err)
	}
}

func TestToStatusBudget(t *testing.T) {
	err := toStatus(domain.ErrBudgetExceeded)
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("код = %s", status.Code(err))
	}
	err = toStatus(domain.Invalid("нужна дата"))
	if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != "нужна дата" {
		t.Fatalf("валидация = %v", err)
	}
}
