package module

import (
	"encoding/json"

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
		values := particle.Args(args)
		if err := values.Expect(1); err != nil {
			return nil, err
		}

		text, err := values.String(0)
		if err != nil {
			return nil, err
		}

		var value any
		if err = json.Unmarshal([]byte(text), &value); err != nil {
			return []any{nil, err}, nil
		}

		return []any{value, nil}, nil
	}), true
}
