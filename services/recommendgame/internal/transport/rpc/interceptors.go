package rpc

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RecoveryInterceptor turns a panic in a handler into an Internal error
// instead of crashing the whole process.
func RecoveryInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (response any, err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(ctx, "panic in grpc handler",
					"method", info.FullMethod, "panic", recovered, "stack", string(debug.Stack()))
				response, err = nil, status.Error(codes.Internal, "internal error")
			}
		}()

		return handler(ctx, request)
	}
}

// LoggingInterceptor logs every call with its method, status code and duration.
func LoggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		response, err := handler(ctx, request)

		code := status.Code(err)
		level := slog.LevelInfo
		if code == codes.Internal || code == codes.Unknown {
			level = slog.LevelError
		}
		attrs := []any{"method", info.FullMethod, "code", code.String(), "duration", time.Since(start)}
		if err != nil {
			// the full error stays in the server log; the client only gets its status
			attrs = append(attrs, "error", err.Error())
		}
		logger.Log(ctx, level, "grpc call", attrs...)

		return response, err
	}
}

// UnaryInterceptors returns the interceptors of the recommendgame server, outermost first.
//
// Logging wraps Recovery: a panic is turned into an Internal error by the inner
// Recovery, so the outer Logging still sees the finished call and writes its
// "grpc call" line (method, code, duration) for it.
func UnaryInterceptors(logger *slog.Logger) []grpc.UnaryServerInterceptor {
	return []grpc.UnaryServerInterceptor{
		LoggingInterceptor(logger),
		RecoveryInterceptor(logger),
	}
}
