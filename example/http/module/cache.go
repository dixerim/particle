package module

import (
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/octetworks/particle"
)

func NewCache() *Cache {
	return &Cache{items: make(map[string]any)}
}

type Cache struct {
	mu    sync.RWMutex
	items map[string]any
	next  atomic.Int64
}

func (m *Cache) Name() string {
	return "cache"
}

func (m *Cache) Lookup(name string) (any, bool) {
	switch name {
	case "Set":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			values := particle.Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			value, err := values.Value(0)
			if err != nil {
				return nil, err
			}

			id := strconv.FormatInt(m.next.Add(1), 10)

			m.mu.Lock()
			m.items[id] = value
			m.mu.Unlock()

			return []any{id}, nil
		}), true
	case "Get":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			values := particle.Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			id, err := values.String(0)
			if err != nil {
				return nil, err
			}

			m.mu.RLock()
			value, ok := m.items[id]
			m.mu.RUnlock()

			return []any{value, ok}, nil
		}), true
	default:
		return nil, false
	}
}
