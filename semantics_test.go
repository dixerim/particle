package particle

import (
	"math"
	"strings"
	"testing"
)

func TestEvaluationOrder(t *testing.T) {
	host := newEvaluatorHost()

	ev, err := evaluateSource(t, `
test = module("test");
items = [0, 0, 0, 0, 0, 0];
items[test.Counter()] = test.Counter();
items[test.Counter()] += test.Counter();
firstArg, secondArg = test.Echo(test.Counter(), test.Counter());
`, host)
	if err != nil {
		t.Fatal(err)
	}

	if host.count != 6 {
		t.Fatalf("expected 6 evaluations, got %d", host.count)
	}

	items := variable(t, ev, "items").(*Array)

	assigned, err := items.Get(1)
	if err != nil || assigned != int64(2) {
		t.Fatalf("expected items[1] = 2, got %#v (%v)", assigned, err)
	}

	compound, err := items.Get(3)
	if err != nil || compound != int64(4) {
		t.Fatalf("expected items[3] = 4, got %#v (%v)", compound, err)
	}

	if first := variable(t, ev, "firstArg"); first != int64(5) {
		t.Fatalf("expected first argument 5, got %#v", first)
	}

	if second := variable(t, ev, "secondArg"); second != int64(6) {
		t.Fatalf("expected second argument 6, got %#v", second)
	}
}

func TestDuplicateMapKeysLastWins(t *testing.T) {
	ev, err := evaluateSource(t, `mapping = {"key": 1, "key": 2};`, newEvaluatorHost())
	if err != nil {
		t.Fatal(err)
	}

	mapping := variable(t, ev, "mapping").(*Map)
	if value := mapping.Get("key"); value != int64(2) {
		t.Fatalf("expected last value 2, got %#v", value)
	}
}

func TestNumericEdgeCases(t *testing.T) {
	ev, err := evaluateSource(t, `
test = module("test");
overflow = 9223372036854775807 + 1;
minDivision = -9223372036854775807 - 1;
minDivision /= -1;
nan = test.NaN();
inf = test.Inf();
nanTruthy = false;
if nan {
    nanTruthy = true;
}
nanEqual = nan == nan;
nanLess = nan < 1;
infGreater = inf > 1;
infEqual = inf == inf;
precision = 9007199254740993 == 9007199254740992.0;
`, newEvaluatorHost())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		want any
	}{
		{name: "overflow", want: int64(math.MinInt64)},
		{name: "minDivision", want: int64(math.MinInt64)},
		{name: "nanTruthy", want: true},
		{name: "nanEqual", want: false},
		{name: "nanLess", want: false},
		{name: "infGreater", want: true},
		{name: "infEqual", want: true},
		{name: "precision", want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if value := variable(t, ev, test.name); value != test.want {
				t.Fatalf("expected %#v, got %#v", test.want, value)
			}
		})
	}
}

func TestNonComparableNativeEquality(t *testing.T) {
	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
value = test.NonComparable() == test.NonComparable();
`), "main.ptc", newEvaluatorHost())
	if err != nil {
		t.Fatal(err)
	}

	err = program.Configure()
	if err == nil || !strings.Contains(err.Error(), "cannot compare") {
		t.Fatalf("expected comparison error, got %v", err)
	}
}

func TestHostFuncCopiesCollections(t *testing.T) {
	host := newEvaluatorHost()

	_, err := evaluateSource(t, `
test = module("test");
mapping = {"key": "before"};
test.Record(mapping);
mapping["key"] = "after";
`, host)
	if err != nil {
		t.Fatal(err)
	}

	if len(host.recorded) != 1 {
		t.Fatalf("expected one recorded argument, got %#v", host.recorded)
	}

	recorded, ok := host.recorded[0].(map[string]any)
	if !ok || recorded["key"] != "before" {
		t.Fatalf("expected copied map value before, got %#v", host.recorded[0])
	}
}

func TestCallbackCollectionEscapeIsMutable(t *testing.T) {
	host := newEvaluatorHost()

	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
sink = test.Sink;
test.Register(func() {
    local = [1];
    sink(local);
});
`), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	if _, err = closureAt(t, host, 0).Call(); err != nil {
		t.Fatal(err)
	}

	if len(host.sink.values) != 1 {
		t.Fatalf("expected one escaped value, got %#v", host.sink.values)
	}

	escaped, ok := host.sink.values[0].(*Array)
	if !ok {
		t.Fatalf("expected escaped array, got %T", host.sink.values[0])
	}

	if escaped.Frozen() {
		t.Fatal("callback-created collection must not be frozen")
	}

	if err = escaped.Set(0, int64(2)); err != nil {
		t.Fatal(err)
	}
}
