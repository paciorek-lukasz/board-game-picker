package rpc

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var discardLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestRecoveryInterceptor_PanicBecomesInternal(t *testing.T) {
	handler := func(context.Context, any) (any, error) { panic("boom") }

	resp, err := RecoveryInterceptor(discardLogger)(
		context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/catalog.CatalogService/GetGame"}, handler)

	if got := status.Code(err); got != codes.Internal {
		t.Fatalf("code = %v, want %v (err=%v)", got, codes.Internal, err)
	}
	if resp != nil {
		t.Errorf("resp = %v, want nil", resp)
	}
}

func TestRecoveryInterceptor_PassesThroughHandlerResult(t *testing.T) {
	handler := func(context.Context, any) (any, error) { return "ok", nil }

	resp, err := RecoveryInterceptor(discardLogger)(
		context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/x"}, handler)

	if err != nil || resp != "ok" {
		t.Errorf("got (%v, %v), want (ok, nil)", resp, err)
	}
}
