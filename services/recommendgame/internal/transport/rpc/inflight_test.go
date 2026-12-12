package rpc

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func callThrough(interceptor grpc.UnaryServerInterceptor, method string, handler grpc.UnaryHandler) (any, error) {
	return interceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: method}, handler)
}

func answer(context.Context, any) (any, error) { return "answer", nil }

// busyInterceptor has all its places taken by calls that wait for release to be closed.
func busyInterceptor(t *testing.T, places int) (interceptor grpc.UnaryServerInterceptor, release func()) {
	t.Helper()
	interceptor = InFlightLimitInterceptor(places)
	started, unblock, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	for range places {
		go func() {
			_, _ = callThrough(interceptor, "/recommendgame.RecommendGameService/GetSimilarGames",
				func(context.Context, any) (any, error) {
					started <- struct{}{}
					<-unblock
					return nil, nil
				})
			finished <- struct{}{}
		}()
		<-started
	}
	return interceptor, func() {
		close(unblock)
		for range places {
			<-finished
		}
	}
}

func TestInFlightLimit_RejectsTheCallOverTheLimitAtOnce(t *testing.T) {
	interceptor, release := busyInterceptor(t, 3)
	defer release()
	called := false

	_, err := callThrough(interceptor, "/recommendgame.RecommendGameService/GetBasedOnRatings",
		func(context.Context, any) (any, error) { called = true; return nil, nil })

	if status.Code(err) != codes.ResourceExhausted || called {
		t.Errorf("err = %v, handler called = %v, want ResourceExhausted without calling the handler", err, called)
	}
}

// A service that is busy must still say that it is alive, otherwise Kubernetes restarts it.
func TestInFlightLimit_LetsTheHealthCheckThrough(t *testing.T) {
	interceptor, release := busyInterceptor(t, 1)
	defer release()

	got, err := callThrough(interceptor, "/grpc.health.v1.Health/Check", answer)

	if err != nil || got != "answer" {
		t.Errorf("got (%v, %v), want the health check to be answered", got, err)
	}
}

func TestInFlightLimit_GivesThePlaceBackAfterTheCall(t *testing.T) {
	interceptor := InFlightLimitInterceptor(1)
	handlers := map[string]grpc.UnaryHandler{
		"a success": answer,
		"an error": func(context.Context, any) (any, error) {
			return nil, status.Error(codes.Unavailable, "down")
		},
		"a panic": func(context.Context, any) (any, error) { panic("boom") },
	}
	for name, handler := range handlers {
		func() {
			defer func() { _ = recover() }()
			_, _ = callThrough(interceptor, "/recommendgame.RecommendGameService/GetSimilarGames", handler)
		}()

		if _, err := callThrough(interceptor, "/recommendgame.RecommendGameService/GetSimilarGames", answer); err != nil {
			t.Errorf("after %s: err = %v, the place was not given back", name, err)
		}
	}
}

// Thousands of rejections a second must not fill the log of an info level service.
func TestLogging_RejectedCallsAreLoggedOnlyAtDebugLevel(t *testing.T) {
	for _, tt := range []struct {
		level      slog.Level
		wantLogged bool
	}{{slog.LevelInfo, false}, {slog.LevelDebug, true}} {
		var output bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: tt.level}))

		_, _ = callThrough(LoggingInterceptor(logger), "/recommendgame.RecommendGameService/GetSimilarGames",
			func(context.Context, any) (any, error) { return nil, status.Error(codes.ResourceExhausted, "busy") })

		if logged := output.Len() > 0; logged != tt.wantLogged {
			t.Errorf("at level %s: logged = %v, want %v", tt.level, logged, tt.wantLogged)
		}
	}
}
