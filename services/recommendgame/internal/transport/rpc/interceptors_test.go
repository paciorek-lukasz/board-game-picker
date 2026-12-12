package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

var discardLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestRecoveryInterceptor_PanicBecomesInternal(t *testing.T) {
	handler := func(context.Context, any) (any, error) { panic("boom") }

	response, err := RecoveryInterceptor(discardLogger)(
		context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/recommendgame.RecommendGameService/GetRecommendation"}, handler)

	if got := status.Code(err); got != codes.Internal {
		t.Fatalf("code = %v, want %v (err=%v)", got, codes.Internal, err)
	}
	if response != nil {
		t.Errorf("response = %v, want nil", response)
	}
}

func TestRecoveryInterceptor_PassesThroughHandlerResult(t *testing.T) {
	handler := func(context.Context, any) (any, error) { return "ok", nil }

	response, err := RecoveryInterceptor(discardLogger)(
		context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/x"}, handler)

	if err != nil || response != "ok" {
		t.Errorf("got (%v, %v), want (ok, nil)", response, err)
	}
}

// TestUnaryInterceptors_LogCallsThatPanicked runs the real interceptor chain on an
// in-memory gRPC server: a handler panic must reach the client as Internal AND be
// recorded by the "grpc call" log line (so Logging has to wrap Recovery).
func TestUnaryInterceptors_LogCallsThatPanicked(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	lis := bufconn.Listen(1 << 16)
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(UnaryInterceptors(logger, 10)...))
	srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "test.Panicker",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Boom",
			// Same shape as generated code: decode the request, then run the interceptor chain around the handler.
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				in := &emptypb.Empty{}
				if err := dec(in); err != nil {
					return nil, err
				}
				boom := func(context.Context, any) (any, error) { panic("boom") }
				if interceptor == nil {
					return boom(ctx, in)
				}
				return interceptor(ctx, in, &grpc.UnaryServerInfo{Server: srv, FullMethod: "/test.Panicker/Boom"}, boom)
			},
		}},
	}, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	err = conn.Invoke(context.Background(), "/test.Panicker/Boom", &emptypb.Empty{}, &emptypb.Empty{})

	if got := status.Code(err); got != codes.Internal {
		t.Fatalf("client code = %v, want %v (err=%v)", got, codes.Internal, err)
	}

	var found bool
	for _, line := range bytes.Split(logs.Bytes(), []byte("\n")) {
		var entry map[string]any
		if json.Unmarshal(line, &entry) != nil {
			continue
		}
		if entry["msg"] == "grpc call" && entry["method"] == "/test.Panicker/Boom" && entry["code"] == "Internal" {
			found = true
		}
	}
	if !found {
		t.Errorf("no \"grpc call\" log entry with code Internal for the panicking call; logs:\n%s", logs.String())
	}
}
