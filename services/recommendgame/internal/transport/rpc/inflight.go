package rpc

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/limiter"
)

// InFlightLimitInterceptor bounds how many calls are served at the same time, which bounds the
// memory the service needs. A call over the limit is rejected at once with ResourceExhausted,
// before it reads anything: waiting would only keep its memory in use. The health check is not
// counted, so that a busy service is not restarted as a dead one.
func InFlightLimitInterceptor(maxInFlight int) grpc.UnaryServerInterceptor {
	places := limiter.New(maxInFlight)
	healthMethods := "/" + healthpb.Health_ServiceDesc.ServiceName + "/"

	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if strings.HasPrefix(info.FullMethod, healthMethods) {
			return handler(ctx, request)
		}
		release, ok := places.TryAcquire()
		if !ok {
			return nil, status.Error(codes.ResourceExhausted, "the service is busy, try again in a moment")
		}
		defer release()

		return handler(ctx, request)
	}
}
