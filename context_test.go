package particle

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type contextKey string

const testContextKey contextKey = "key"

type contextHost struct {
	cancel   context.CancelFunc
	callback Callable
	seen     context.Context
}

func (h *contextHost) Name() string {
	return "test"
}

func (h *contextHost) Lookup(name string) (any, bool) {
	switch name {
	case "Check":
		return HostFuncContext(func(ctx context.Context, args ...any) ([]any, error) {
			h.seen = ctx

			return nil, nil
		}), true
	case "Cancel":
		return HostFunc(func(args ...any) ([]any, error) {
			h.cancel()

			return nil, nil
		}), true
	case "Register":
		return HostFunc(func(args ...any) ([]any, error) {
			values := Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			callback, err := values.Callable(0)
			if err != nil {
				return nil, err
			}

			h.callback = callback

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func TestConfigureContextPropagates(t *testing.T) {
	host := &contextHost{}

	program, err := compileTestProgram(t, sourceFS("test = module(\"test\");\ntest.Check();\n"), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.WithValue(context.Background(), testContextKey, "request")

	if err = program.ConfigureContext(ctx); err != nil {
		t.Fatal(err)
	}

	if host.seen == nil || host.seen.Value(testContextKey) != "request" {
		t.Fatalf("expected propagated context, got %v", host.seen)
	}
}

func TestConfigureContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	host := &contextHost{cancel: cancel}

	program, err := compileTestProgram(t, sourceFS(
		"test = module(\"test\");\ntest.Cancel();\nvalue = 1;\n",
	), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	err = program.ConfigureContext(ctx)
	want := "main.ptc:3:1: context canceled"
	if err == nil || !strings.Contains(err.Error(), want) || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestConfigureContextLoopCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	host := &contextHost{cancel: cancel}

	program, err := compileTestProgram(t, sourceFS(
		"test = module(\"test\");\nfor value in [1, 2] {\n    test.Cancel();\n}\n",
	), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	err = program.ConfigureContext(ctx)
	want := "main.ptc:2:1: context canceled"
	if err == nil || !strings.Contains(err.Error(), want) || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestConfigureContextNil(t *testing.T) {
	program, err := compileTestProgram(t, sourceFS("value = 1;\n"), "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	if err = program.ConfigureContext(nil); err != nil { //nolint:staticcheck // nil is treated as context.Background()
		t.Fatal(err)
	}
}

func TestConfigureContextAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	program, err := compileTestProgram(t, sourceFS("value = 1;\n"), "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	err = program.ConfigureContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestClosureCallContext(t *testing.T) {
	host := &contextHost{}

	program, err := compileTestProgram(t, sourceFS(
		"test = module(\"test\");\ntest.Register(func() { test.Check(); });\n",
	), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	if host.callback == nil {
		t.Fatal("expected registered callback")
	}

	ctx := context.WithValue(context.Background(), testContextKey, "callback")

	if _, err = CallWithContext(ctx, host.callback); err != nil {
		t.Fatal(err)
	}

	if host.seen == nil || host.seen.Value(testContextKey) != "callback" {
		t.Fatalf("expected propagated context, got %v", host.seen)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err = CallWithContext(cancelled, host.callback); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestCallWithContextFallback(t *testing.T) {
	called := false

	callable := HostFunc(func(args ...any) ([]any, error) {
		called = true

		return nil, nil
	})

	if _, err := CallWithContext(context.Background(), callable); err != nil {
		t.Fatal(err)
	}

	if !called {
		t.Fatal("expected fallback call")
	}
}
