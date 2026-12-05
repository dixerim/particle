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
			id := strconv.FormatInt(m.next.Add(1), 10)

			m.mu.Lock()
			m.items[id] = args[0]
			m.mu.Unlock()

			return []any{id}, nil
		}), true
	case "Get":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			id, _ := args[0].(string)

			m.mu.RLock()
			value, ok := m.items[id]
			m.mu.RUnlock()

			return []any{value, ok}, nil
		}), true
	default:
		return nil, false
	}
}
