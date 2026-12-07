package particle

import (
	"context"
	"errors"
	"fmt"
)

// Closure is a Particle callback with its captured environment.
type Closure struct {
	program  *Program
	node     *funcExpr
	captured map[string]any
	imports  map[string]map[string]any
}

func (c *Closure) freeze() {
	for _, value := range c.captured {
		Freeze(value)
	}

	for _, members := range c.imports {
		for _, value := range members {
			Freeze(value)
		}
	}
}

// CallContext invokes the callback with ctx and propagates it to module calls.
// A nil ctx is treated as context.Background().
func (c *Closure) CallContext(ctx context.Context, args ...any) ([]any, error) {
	if len(args) != len(c.node.Params) {
		return nil, fmt.Errorf("%s: callback expects %d arguments, got %d", c.node.Pos, len(c.node.Params), len(args))
	}

	if ctx == nil {
		ctx = context.Background()
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var vars map[string]any

	if len(args) != 0 {
		vars = make(map[string]any, len(args))

		for i, param := range c.node.Params {
			vars[param] = fromGo(args[i])
		}
	}

	scope := fileScope{
		vars:            vars,
		captured:        c.captured,
		capturedImports: c.imports,
	}

	ev := evaluator{
		program: c.program,
		ctx:     ctx,
	}

	err := ev.block(&scope, c.node.Body)

	if signal, ok := errors.AsType[returnSignal](err); ok {
		if signal.value == nil {
			return nil, nil
		}

		failure, ok := signal.value.(error)
		if !ok {
			return nil, fmt.Errorf("%s: return expects an error or null, got %T", signal.pos, signal.value)
		}

		return nil, fmt.Errorf("%s: %w", signal.pos, failure)
	}

	if err != nil {
		return nil, diagnose(c.node.Pos, err)
	}

	return nil, nil
}

// Call invokes the callback with a background context.
func (c *Closure) Call(args ...any) ([]any, error) {
	return c.CallContext(context.Background(), args...)
}

var _ ContextCallable = (*Closure)(nil)
