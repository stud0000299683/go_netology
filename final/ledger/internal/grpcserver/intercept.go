package grpcserver

import (
	"context"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"ledger/internal/userid"
)

// UserIDInterceptor читает x-user-id из метаданных Gateway и кладёт его в context.
// Порт Ledger внутри Compose наружу не публикуется, поэтому id приходит только от Gateway.
func UserIDInterceptor(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "нет пользователя")
	}
	values := md.Get("x-user-id")
	if len(values) == 0 {
		return nil, status.Error(codes.Unauthenticated, "нет пользователя")
	}
	id, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || id <= 0 {
		return nil, status.Error(codes.Unauthenticated, "нет пользователя")
	}
	return handler(userid.With(ctx, id), req)
}
