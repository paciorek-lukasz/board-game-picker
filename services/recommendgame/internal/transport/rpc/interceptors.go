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

// LoggingInterceptor logs every call with its method, status code and duration. A call rejected
// because the service is busy is logged only at debug level: there can be thousands of them a
// second, and writing them would cost the memory and CPU that rejecting saves.
func LoggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		response, err := handler(ctx, request)

		code := status.Code(err)
		level := slog.LevelInfo
		switch code {
		case codes.Internal, codes.Unknown:
			level = slog.LevelError
		case codes.ResourceExhausted:
			level = slog.LevelDebug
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
// "grpc call" line (method, code, duration) for it. The limit of calls in flight is inside
// both, so that a rejected call is logged too.
func UnaryInterceptors(logger *slog.Logger, maxInFlight int) []grpc.UnaryServerInterceptor {
	return []grpc.UnaryServerInterceptor{
		LoggingInterceptor(logger),
		RecoveryInterceptor(logger),
		InFlightLimitInterceptor(maxInFlight),
	}
}
