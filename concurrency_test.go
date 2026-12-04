package particle

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

type concurrentHost struct {
	calls atomic.Int64
}

func (h *concurrentHost) Name() string {
	return "test"
}

func (h *concurrentHost) Lookup(name string) (any, bool) {
	if name != "Record" {
		return nil, false
	}

	return HostFunc(func(args ...any) ([]any, error) {
		h.calls.Add(1)

		return nil, nil
	}), true
}

type concurrentInvoker struct {
	closure *Closure
	inputs  <-chan int64
	errors  chan<- error
	wait    *sync.WaitGroup
}

func (i *concurrentInvoker) run() {
	for input := range i.inputs {
		if _, err := i.closure.Call(input); err != nil {
			i.errors <- err
		}
	}

	i.wait.Done()
}

func TestConcurrentCallbackInvocations(t *testing.T) {
	const workers = 8
	const inputsPerWorker = 100

	host := &concurrentHost{}

	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
value = 1;
handler = func(input) {
    local = input + value;
    test.Record(local);
};
`), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	ev := newEvaluator(program)
	if err = ev.file(program.entry); err != nil {
		t.Fatal(err)
	}

	ev.freeze()

	handler, ok := ev.files["main.ptc"].vars["handler"].(*Closure)
	if !ok {
		t.Fatal("expected closure handler")
	}

	inputs := make(chan int64)
	errors := make(chan error, workers*inputsPerWorker)

	var wait sync.WaitGroup

	for range workers {
		wait.Add(1)

		invoker := &concurrentInvoker{
			closure: handler,
			inputs:  inputs,
			errors:  errors,
			wait:    &wait,
		}

		go invoker.run()
	}

	for input := range workers * inputsPerWorker {
		inputs <- int64(input)
	}

	close(inputs)
	wait.Wait()
	close(errors)

	for err := range errors {
		t.Fatal(err)
	}

	if got, want := host.calls.Load(), int64(workers*inputsPerWorker); got != want {
		t.Fatalf("expected %d calls, got %d", want, got)
	}
}

type endToEndHost struct {
	mu       sync.Mutex
	callback Callable
	values   []any
}

func (h *endToEndHost) Name() string {
	return "test"
}

func (h *endToEndHost) Lookup(name string) (any, bool) {
	switch name {
	case "On":
		return HostFunc(func(args ...any) ([]any, error) {
			callback, ok := args[0].(Callable)
			if !ok {
				return nil, fmt.Errorf("callback expected, got %T", args[0])
			}

			h.mu.Lock()
			h.callback = callback
			h.mu.Unlock()

			return nil, nil
		}), true
	case "Record":
		return HostFunc(func(args ...any) ([]any, error) {
			h.mu.Lock()
			h.values = append(h.values, args...)
			h.mu.Unlock()

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func (h *endToEndHost) registered() Callable {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.callback
}

func (h *endToEndHost) recorded() []any {
	h.mu.Lock()
	defer h.mu.Unlock()

	return slices.Clone(h.values)
}

func TestEndToEndConfigAndCallback(t *testing.T) {
	host := &endToEndHost{}

	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
config = {"delta": 2};
test.On(func(value) {
    test.Record(value + config["delta"]);
});
`), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	callback := host.registered()
	if callback == nil {
		t.Fatal("expected registered callback")
	}

	closure, ok := callback.(*Closure)
	if !ok {
		t.Fatalf("expected closure, got %T", callback)
	}

	config, ok := closure.captured["config"].(*Map)
	if !ok || !config.Frozen() {
		t.Fatalf("expected frozen config capture, got %#v", closure.captured["config"])
	}

	if _, err = callback.Call(int64(3)); err != nil {
		t.Fatal(err)
	}

	if values := host.recorded(); !slices.Equal(values, []any{int64(5)}) {
		t.Fatalf("unexpected callback result: %#v", values)
	}
}
