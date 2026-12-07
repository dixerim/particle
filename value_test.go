package particle

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestNewArrayCopies(t *testing.T) {
	items := []any{int64(1)}
	array := NewArray(items)

	items[0] = int64(2)

	value, err := array.Get(0)
	if err != nil || value != int64(1) {
		t.Fatalf("expected copied array value 1, got %#v (%v)", value, err)
	}
}

func TestNewMapCopies(t *testing.T) {
	items := map[string]any{"key": int64(1)}
	mapping := NewMap(items)

	items["key"] = int64(2)

	if value := mapping.Get("key"); value != int64(1) {
		t.Fatalf("expected copied map value 1, got %#v", value)
	}
}

func TestNewMapNil(t *testing.T) {
	mapping := NewMap(nil)

	if err := mapping.Set("key", int64(1)); err != nil {
		t.Fatal(err)
	}

	if value := mapping.Get("key"); value != int64(1) {
		t.Fatalf("expected map value 1, got %#v", value)
	}
}

func TestArrayValue(t *testing.T) {
	array := NewArray([]any{int64(1), "two"})

	if array.Len() != 2 {
		t.Fatalf("expected length 2, got %d", array.Len())
	}

	value, err := array.Get(0)
	if err != nil || value != int64(1) {
		t.Fatalf("expected 1, got %v (%v)", value, err)
	}

	if err = array.Set(0, "one"); err != nil {
		t.Fatal(err)
	}

	value, err = array.Get(0)
	if err != nil || value != "one" {
		t.Fatalf("expected \"one\", got %v (%v)", value, err)
	}

	if _, err = array.Get(-1); err == nil {
		t.Fatal("expected negative index error")
	}

	if _, err = array.Get(2); err == nil {
		t.Fatal("expected out-of-range index error")
	}

	if err = array.Set(2, nil); err == nil {
		t.Fatal("expected out-of-range assignment error")
	}
}

func TestArrayFrozen(t *testing.T) {
	array := NewArray([]any{int64(1)})

	Freeze(array)

	if !array.Frozen() {
		t.Fatal("expected frozen array")
	}

	if err := array.Set(0, int64(2)); err == nil {
		t.Fatal("expected frozen assignment error")
	}

	value, err := array.Get(0)
	if err != nil || value != int64(1) {
		t.Fatalf("frozen value changed: %v (%v)", value, err)
	}
}

func TestMapValue(t *testing.T) {
	mapping := NewMap(map[string]any{"a": int64(1)})

	if mapping.Len() != 1 {
		t.Fatalf("expected length 1, got %d", mapping.Len())
	}

	if value := mapping.Get("a"); value != int64(1) {
		t.Fatalf("expected 1, got %v", value)
	}

	if value := mapping.Get("missing"); value != nil {
		t.Fatalf("expected null for missing key, got %v", value)
	}

	if err := mapping.Set("a", int64(2)); err != nil {
		t.Fatal(err)
	}

	if err := mapping.Set("b", int64(3)); err != nil {
		t.Fatal(err)
	}

	if mapping.Get("a") != int64(2) || mapping.Get("b") != int64(3) {
		t.Fatalf("unexpected map values: %v", mapping.items)
	}
}

func TestMapFrozen(t *testing.T) {
	mapping := NewMap(map[string]any{"a": int64(1)})

	Freeze(mapping)

	if !mapping.Frozen() {
		t.Fatal("expected frozen map")
	}

	if err := mapping.Set("a", int64(2)); err == nil {
		t.Fatal("expected frozen assignment error")
	}

	if err := mapping.Set("b", int64(3)); err == nil {
		t.Fatal("expected frozen insert error")
	}
}

func TestFreezeRecursive(t *testing.T) {
	inner := NewArray([]any{int64(1)})
	mapping := NewMap(map[string]any{"inner": inner})
	outer := NewArray([]any{mapping, inner})

	Freeze(outer)

	if !outer.Frozen() || !mapping.Frozen() || !inner.Frozen() {
		t.Fatal("expected every reachable collection to be frozen")
	}
}

func TestFreezeCycle(t *testing.T) {
	mapping := NewMap(map[string]any{})
	array := NewArray([]any{mapping})
	mapping.items["array"] = array

	Freeze(array)

	if !array.Frozen() || !mapping.Frozen() {
		t.Fatal("expected cyclic collections to be frozen")
	}
}

func TestFreezeSkipsNativeObjects(t *testing.T) {
	array := NewArray([]any{int64(1)})
	host := &struct{ Value *Array }{Value: array}

	Freeze(host)

	if array.Frozen() {
		t.Fatal("native object internals must not be frozen")
	}
}

func TestTruthiness(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  bool
	}{
		{name: "null", value: nil, want: false},
		{name: "false", value: false, want: false},
		{name: "true", value: true, want: true},
		{name: "zero", value: int64(0), want: false},
		{name: "number", value: int64(1), want: true},
		{name: "zero float", value: float64(0), want: false},
		{name: "float", value: float64(0.5), want: true},
		{name: "empty string", value: "", want: false},
		{name: "string", value: "x", want: true},
		{name: "empty array", value: NewArray(nil), want: false},
		{name: "array", value: NewArray([]any{int64(1)}), want: true},
		{name: "empty map", value: NewMap(nil), want: false},
		{name: "map", value: NewMap(map[string]any{"a": int64(1)}), want: true},
		{name: "error", value: errors.New("failed"), want: true},
		{name: "native object", value: struct{}{}, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := truthy(test.value); got != test.want {
				t.Fatalf("expected %v, got %v", test.want, got)
			}
		})
	}
}

func TestGoBridgeFromGo(t *testing.T) {
	cause := errors.New("failed")

	tests := []struct {
		name  string
		value any
		want  any
	}{
		{name: "null", value: nil, want: nil},
		{name: "nil array", value: (*Array)(nil), want: nil},
		{name: "nil map", value: (*Map)(nil), want: nil},
		{name: "bool", value: true, want: true},
		{name: "string", value: "text", want: "text"},
		{name: "int", value: 1, want: int64(1)},
		{name: "int8", value: int8(-1), want: int64(-1)},
		{name: "uint", value: uint(2), want: int64(2)},
		{name: "large uint", value: uint64(math.MaxInt64) + 1, want: float64(uint64(math.MaxInt64) + 1)},
		{name: "float", value: 1.5, want: 1.5},
		{name: "error", value: cause, want: cause},
		{name: "strings", value: []string{"a", "b"}, want: NewArray([]any{"a", "b"})},
		{name: "numbers", value: []int{1, 2}, want: NewArray([]any{int64(1), int64(2)})},
		{name: "map", value: map[string]int{"a": 1}, want: NewMap(map[string]any{"a": int64(1)})},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := fromGo(test.value); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("expected %#v, got %#v", test.want, got)
			}
		})
	}
}

func TestGoBridgeFromGoNativeObject(t *testing.T) {
	type native struct {
		Name string
	}

	value := &native{Name: "test"}

	if got := fromGo(value); got != value {
		t.Fatalf("expected the same native object, got %#v", got)
	}
}

func TestGoBridgeFromGoNonStringMap(t *testing.T) {
	value := map[int]string{1: "a"}

	if got := fromGo(value); !reflect.DeepEqual(got, value) {
		t.Fatalf("expected the same map, got %#v", got)
	}
}

func TestGoBridgeToGo(t *testing.T) {
	value := NewMap(map[string]any{
		"array": NewArray([]any{int64(1), "two"}),
		"error": errors.New("failed"),
	})

	got, ok := toGo(value).(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %#v", toGo(value))
	}

	if !reflect.DeepEqual(got["array"], []any{int64(1), "two"}) {
		t.Fatalf("unexpected array bridge: %#v", got["array"])
	}

	if _, ok = got["error"].(error); !ok {
		t.Fatalf("expected error to pass through, got %#v", got["error"])
	}
}
