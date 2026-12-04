package particle

import (
	"errors"
	"fmt"
	"path"
	"slices"
)

var (
	errBreak    = errors.New("break")
	errContinue = errors.New("continue")
)

type returnSignal struct {
	file  string
	value any
}

func (s returnSignal) Error() string {
	return "return"
}

type fileScope struct {
	name            string
	vars            map[string]any
	captured        map[string]any
	imports         map[string]*fileScope
	capturedImports map[string]map[string]any
	bindings        []map[string]any
}

func (s *fileScope) push(bindings map[string]any) {
	s.bindings = append(s.bindings, bindings)
}

func (s *fileScope) pop() {
	s.bindings = s.bindings[:len(s.bindings)-1]
}

func (s *fileScope) lookup(name string) (any, bool) {
	for _, binding := range slices.Backward(s.bindings) {
		if value, ok := binding[name]; ok {
			return value, true
		}
	}

	if value, ok := s.vars[name]; ok {
		return value, true
	}

	value, ok := s.captured[name]

	return value, ok
}

func (s *fileScope) importMember(alias, name string) (any, bool) {
	if imported, ok := s.imports[alias]; ok {
		value, ok := imported.vars[name]

		return value, ok
	}

	if members, ok := s.capturedImports[alias]; ok {
		value, ok := members[name]

		return value, ok
	}

	return nil, false
}

func (s *fileScope) assign(name string, value any) {
	for _, binding := range slices.Backward(s.bindings) {
		if _, ok := binding[name]; ok {
			binding[name] = value

			return
		}
	}

	s.vars[name] = value
}

type evaluator struct {
	program  *Program
	files    map[string]*fileScope
	active   map[string]bool
	done     map[string]bool
	closures []*Closure
}

func newEvaluator(program *Program) *evaluator {
	return &evaluator{
		program: program,
		files:   make(map[string]*fileScope),
		active:  make(map[string]bool),
		done:    make(map[string]bool),
	}
}

func (ev *evaluator) file(name string) error {
	if ev.done[name] {
		return nil
	}

	if ev.active[name] {
		return fmt.Errorf("%s: import cycle", name)
	}

	source, ok := ev.program.files[name]
	if !ok {
		return fmt.Errorf("%s: file is not loaded", name)
	}

	scope := &fileScope{
		name:    name,
		vars:    make(map[string]any),
		imports: make(map[string]*fileScope),
	}

	ev.files[name] = scope
	ev.active[name] = true

	for _, imp := range source.Imports {
		importedName := path.Join(path.Dir(name), imp.Path)

		if err := ev.file(importedName); err != nil {
			return fmt.Errorf("%s: import %q: %w", name, imp.Path, err)
		}

		scope.imports[imp.Alias] = ev.files[importedName]
	}

	if err := ev.block(scope, source.Body); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	delete(ev.active, name)
	ev.done[name] = true

	return nil
}

func (ev *evaluator) block(scope *fileScope, body []*stmt) error {
	for _, node := range body {
		if err := ev.stmt(scope, node); err != nil {
			return err
		}
	}

	return nil
}

func (ev *evaluator) stmt(scope *fileScope, node *stmt) error {
	switch {
	case node.Return != nil:
		if node.Return.Value == nil {
			return returnSignal{file: scope.name}
		}

		value, err := ev.value(scope, node.Return.Value)
		if err != nil {
			return err
		}

		switch v := value.(type) {
		case nil:
			return returnSignal{file: scope.name}
		case error:
			return returnSignal{file: scope.name, value: v}
		default:
			return fmt.Errorf("return expects an error or null, got %T", value)
		}
	case node.Break:
		return errBreak
	case node.Continue:
		return errContinue
	case node.If != nil:
		return ev.ifStmt(scope, node.If)
	case node.For != nil:
		return ev.forStmt(scope, node.For)
	case node.Assign != nil:
		return ev.assign(scope, node.Assign)
	case node.Expr != nil:
		_, err := ev.expr(scope, node.Expr)

		return err
	}

	return nil
}

func (ev *evaluator) ifStmt(scope *fileScope, node *ifStmt) error {
	condition, err := ev.value(scope, node.Cond)
	if err != nil {
		return err
	}

	if truthy(condition) {
		return ev.block(scope, node.Then)
	}

	if node.Else != nil {
		return ev.elseBranch(scope, node.Else)
	}

	return nil
}

func (ev *evaluator) elseBranch(scope *fileScope, node *elseBranch) error {
	if node.If != nil {
		return ev.ifStmt(scope, node.If)
	}

	return ev.block(scope, node.Block)
}

func (ev *evaluator) forStmt(scope *fileScope, node *forStmt) error {
	iterable, err := ev.value(scope, node.Iter)
	if err != nil {
		return err
	}

	switch container := iterable.(type) {
	case *Array:
		for index := 0; index < container.Len(); index++ {
			value, err := container.Get(index)
			if err != nil {
				return err
			}

			bindings := map[string]any{node.First: value}
			if node.Second != "" {
				bindings = map[string]any{node.First: int64(index), node.Second: value}
			}

			stop, err := ev.loopIteration(scope, node.Body, bindings)
			if err != nil {
				return err
			}

			if stop {
				return nil
			}
		}
	case *Map:
		for key, value := range container.items {
			bindings := map[string]any{node.First: value}
			if node.Second != "" {
				bindings = map[string]any{node.First: key, node.Second: value}
			}

			stop, err := ev.loopIteration(scope, node.Body, bindings)
			if err != nil {
				return err
			}

			if stop {
				return nil
			}
		}
	default:
		return fmt.Errorf("cannot iterate over %T", iterable)
	}

	return nil
}

func (ev *evaluator) loopIteration(scope *fileScope, body []*stmt, bindings map[string]any) (bool, error) {
	scope.push(bindings)
	err := ev.block(scope, body)
	scope.pop()

	switch {
	case errors.Is(err, errContinue):
		return false, nil
	case errors.Is(err, errBreak):
		return true, nil
	case err != nil:
		return false, err
	default:
		return false, nil
	}
}

func (ev *evaluator) assign(scope *fileScope, node *assignStmt) error {
	values, err := ev.expr(scope, node.Value)
	if err != nil {
		return err
	}

	if len(values) != len(node.Targets) {
		return fmt.Errorf("assignment expects %d values, got %d", len(node.Targets), len(values))
	}

	for i, lvalue := range node.Targets {
		if err = ev.assignTarget(scope, lvalue, values[i]); err != nil {
			return err
		}
	}

	return nil
}

func (ev *evaluator) assignTarget(scope *fileScope, node *target, value any) error {
	if len(node.Ops) == 0 {
		scope.assign(node.Root, value)

		return nil
	}

	base, ok := scope.lookup(node.Root)
	if !ok {
		return fmt.Errorf("undefined name %q", node.Root)
	}

	for i, op := range node.Ops {
		if i == len(node.Ops)-1 {
			if op.Index != nil {
				index, err := ev.value(scope, op.Index)
				if err != nil {
					return err
				}

				return ev.writeIndex(base, index, value)
			}

			return ev.writeMember(base, op.Field, value)
		}

		next, err := ev.step(scope, base, op)
		if err != nil {
			return err
		}

		base = next
	}

	return nil
}

func (ev *evaluator) freeze() {
	for _, closure := range ev.closures {
		closure.freeze()
	}
}

// Configure executes the entry file and its imports in dependency order.
// It returns nil when configuration completes or when it returns successfully.
func (p *Program) Configure() error {
	ev := newEvaluator(p)
	err := ev.file(p.entry)

	if signal, ok := errors.AsType[returnSignal](err); ok {
		if signal.value == nil {
			ev.freeze()

			return nil
		}

		failure, ok := signal.value.(error)
		if !ok {
			return fmt.Errorf("%s: return expects an error or null, got %T", signal.file, signal.value)
		}

		return fmt.Errorf("%s: %w", signal.file, failure)
	}

	if err != nil {
		return err
	}

	ev.freeze()

	return nil
}
