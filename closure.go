package particle

import "fmt"

// Closure is a Particle callback with its captured environment.
type Closure struct {
	program  *Program
	file     string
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

func (c *Closure) Call(args ...any) ([]any, error) {
	if len(args) != len(c.node.Params) {
		return nil, fmt.Errorf("callback expects %d arguments, got %d", len(c.node.Params), len(args))
	}

	vars := make(map[string]any, len(args))
	for i, param := range c.node.Params {
		vars[param] = fromGo(args[i])
	}

	scope := &fileScope{
		name:            c.file,
		vars:            vars,
		captured:        c.captured,
		capturedImports: c.imports,
	}

	ev := newEvaluator(c.program)

	err := ev.block(scope, c.node.Body)

	if err != nil && err != errReturn {
		return nil, fmt.Errorf("%s: %w", c.file, err)
	}

	return nil, nil
}
