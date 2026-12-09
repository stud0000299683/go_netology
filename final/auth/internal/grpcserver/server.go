// Пакет grpcserver принимает Register и Login и отдаёт их сервису.
package grpcserver

import (
	"context"
	"errors"
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "auth/auth/v1"
	"auth/internal/domain"
	"auth/internal/service"
)

// Server удовлетворяет сгенерированному AuthServiceServer.
type Server struct {
	authv1.UnimplementedAuthServiceServer
	svc *service.Auth
}

// New связывает gRPC-обработчики с сервисом.
func New(svc *service.Auth) *Server {
	return &Server{svc: svc}
}

// Register создаёт пользователя и возвращает JWT.
func (s *Server) Register(ctx context.Context, req *authv1.Credentials) (*authv1.TokenResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "пустой запрос")
	}
	token, err := s.svc.Register(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, toStatus(err)
	}
	return &authv1.TokenResponse{Token: token}, nil
}

// Login проверяет пароль и возвращает JWT.
func (s *Server) Login(ctx context.Context, req *authv1.Credentials) (*authv1.TokenResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "пустой запрос")
	}
	token, err := s.svc.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, toStatus(err)
	}
	return &authv1.TokenResponse{Token: token}, nil
}

func toStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrEmailTaken):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrBadCredentials):
		return status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "превышено время запроса")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "запрос отменён")
	default:
		log.Printf("внутренняя ошибка auth: %v", err)
		return status.Error(codes.Internal, "внутренняя ошибка")
	}
}
