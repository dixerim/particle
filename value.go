package particle

import (
	"fmt"
	"math"
	"reflect"
)

// Value is a Particle value: nil for null, bool, int64 or float64 for numbers,
// string, *Array, *Map, Callable, error, or an opaque native object.
type Value = any

type Array struct {
	items  []any
	frozen bool
}

func NewArray(items []any) *Array {
	return &Array{items: items}
}

func (a *Array) Len() int {
	return len(a.items)
}

func (a *Array) Get(index int) (any, error) {
	if index < 0 || index >= len(a.items) {
		return nil, fmt.Errorf("array index %d is out of range", index)
	}

	return a.items[index], nil
}

func (a *Array) Set(index int, value any) error {
	if a.frozen {
		return fmt.Errorf("array is frozen")
	}

	if index < 0 || index >= len(a.items) {
		return fmt.Errorf("array index %d is out of range", index)
	}

	a.items[index] = value

	return nil
}

func (a *Array) Frozen() bool {
	return a.frozen
}

type Map struct {
	items  map[string]any
	frozen bool
}

func NewMap(items map[string]any) *Map {
	return &Map{items: items}
}

func (m *Map) Len() int {
	return len(m.items)
}

func (m *Map) Get(key string) any {
	return m.items[key]
}

func (m *Map) Set(key string, value any) error {
	if m.frozen {
		return fmt.Errorf("map is frozen")
	}

	m.items[key] = value

	return nil
}

func (m *Map) Frozen() bool {
	return m.frozen
}

func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case int64:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v != ""
	case *Array:
		return v != nil && v.Len() != 0
	case *Map:
		return v != nil && v.Len() != 0
	default:
		return true
	}
}

func fromGo(value any) any {
	switch v := value.(type) {
	case nil, bool, string, int64, float64, Callable, error:
		return v
	case *Array:
		if v == nil {
			return nil
		}

		return v
	case *Map:
		if v == nil {
			return nil
		}

		return v
	}

	reflectValue := reflect.ValueOf(value)

	switch reflectValue.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflectValue.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		unsigned := reflectValue.Uint()
		if unsigned > math.MaxInt64 {
			return float64(unsigned)
		}

		return int64(unsigned)
	case reflect.Float32, reflect.Float64:
		return reflectValue.Float()
	case reflect.String:
		return reflectValue.String()
	case reflect.Bool:
		return reflectValue.Bool()
	case reflect.Slice, reflect.Array:
		items := make([]any, reflectValue.Len())
		for i := range items {
			items[i] = fromGo(reflectValue.Index(i).Interface())
		}

		return NewArray(items)
	case reflect.Map:
		if reflectValue.Type().Key().Kind() != reflect.String {
			return value
		}

		items := make(map[string]any, reflectValue.Len())
		for iter := reflectValue.MapRange(); iter.Next(); {
			items[iter.Key().String()] = fromGo(iter.Value().Interface())
		}

		return NewMap(items)
	default:
		return value
	}
}

func toGo(value any) any {
	switch v := value.(type) {
	case *Array:
		if v == nil {
			return nil
		}

		items := make([]any, len(v.items))
		for i, item := range v.items {
			items[i] = toGo(item)
		}

		return items
	case *Map:
		if v == nil {
			return nil
		}

		items := make(map[string]any, len(v.items))
		for key, item := range v.items {
			items[key] = toGo(item)
		}

		return items
	default:
		return value
	}
}

type freezer struct {
	arrays map[*Array]bool
	maps   map[*Map]bool
}

func (f *freezer) value(value any) {
	switch v := value.(type) {
	case *Array:
		f.array(v)
	case *Map:
		f.mapping(v)
	}
}

func (f *freezer) array(a *Array) {
	if a == nil || f.arrays[a] {
		return
	}

	f.arrays[a] = true
	a.frozen = true

	for _, item := range a.items {
		f.value(item)
	}
}

func (f *freezer) mapping(m *Map) {
	if m == nil || f.maps[m] {
		return
	}

	f.maps[m] = true
	m.frozen = true

	for _, item := range m.items {
		f.value(item)
	}
}

// Freeze recursively freezes every language collection reachable from value.
// Native objects are not traversed.
func Freeze(value any) {
	f := &freezer{
		arrays: make(map[*Array]bool),
		maps:   make(map[*Map]bool),
	}

	f.value(value)
}
