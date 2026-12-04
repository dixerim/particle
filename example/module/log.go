package module

import (
	"fmt"
	"log"

	"github.com/octetworks/particle"
)

func NewLog() *Log {
	return &Log{}
}

type Log struct{}

func (m *Log) Name() string {
	return "log"
}

func (m *Log) Lookup(name string) (any, bool) {
	switch name {
	case "Info":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			log.Printf("info: %s", m.format(args))

			return nil, nil
		}), true
	case "Error":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			log.Printf("error: %s", m.format(args))

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func (m *Log) format(args []any) string {
	if len(args) == 0 {
		return ""
	}

	format, ok := args[0].(string)
	if !ok {
		return fmt.Sprint(args...)
	}

	if len(args) == 1 {
		return format
	}

	if values, ok := args[1].([]any); ok {
		return fmt.Sprintf(format, values...)
	}

	return fmt.Sprintf(format, args[1:]...)
}
