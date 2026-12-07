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
	values := particle.Args(args)

	format, err := values.String(0)
	if err != nil {
		return fmt.Sprint(args...)
	}

	if values.Len() == 1 {
		return format
	}

	if items, err := values.Array(1); err == nil {
		return fmt.Sprintf(format, items...)
	}

	return fmt.Sprintf(format, args[1:]...)
}
