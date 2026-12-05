package module

import (
	"encoding/json"
	"fmt"

	"github.com/octetworks/particle"
)

func NewJSON() *JSON {
	return &JSON{}
}

type JSON struct{}

func (m *JSON) Name() string {
	return "json"
}

func (m *JSON) Lookup(name string) (any, bool) {
	if name != "Decode" {
		return nil, false
	}

	return particle.HostFunc(func(args ...any) ([]any, error) {
		text, ok := args[0].(string)
		if !ok {
			return []any{nil, fmt.Errorf("json.Decode expects a string, got %T", args[0])}, nil
		}

		var value any
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			return []any{nil, err}, nil
		}

		return []any{value, nil}, nil
	}), true
}
