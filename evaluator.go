package particle

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/alecthomas/participle/v2/lexer"
)

var (
	errBreak    = errors.New("break")
	errContinue = errors.New("continue")
)

type returnSignal struct {
	pos   lexer.Position
	value any
}

func (s returnSignal) Error() string {
	return "return"
}

type fileScope struct {
	vars            map[string]any
	captured        map[string]any
	imports         map[string]*fileScope
	capturedImports map[string]map[string]any
	bindings        []map[string]any
}

type reference struct {
	scope *fileScope
	pos   lexer.Position
	root  string
	base  any
	last  *targetOp
	key   any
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

	if s.vars == nil {
		s.vars = make(map[string]any)
	}

	s.vars[name] = value
}

type evaluator struct {
	program  *Program
	ctx      context.Context
	files    map[string]*fileScope
	active   map[string]bool
	done     map[string]bool
	closures []*Closure
}

func newEvaluatorContext(program *Program, ctx context.Context) *evaluator {
	if ctx == nil {
		ctx = context.Background()
	}

	return &evaluator{
		program: program,
		ctx:     ctx,
	}
}

func newEvaluator(program *Program) *evaluator {
	return newEvaluatorContext(program, context.Background())
}

func (ev *evaluator) file(name string) error {
	if ev.files == nil {
		ev.files = make(map[string]*fileScope)
		ev.active = make(map[string]bool)
		ev.done = make(map[string]bool)
	}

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
		vars:    make(map[string]any),
		imports: make(map[string]*fileScope),
	}

	ev.files[name] = scope
	ev.active[name] = true

	for _, imp := range source.Imports {
		importedName := path.Join(path.Dir(name), imp.Path)

		if err := ev.file(importedName); err != nil {
			return fmt.Errorf("%s: import %q: %w", imp.Pos, imp.Path, err)
		}

		scope.imports[imp.Alias] = ev.files[importedName]
	}

	if err := ev.block(scope, source.Body); err != nil {
		if _, ok := errors.AsType[*diagnosticError](err); ok {
			return err
		}

		return fmt.Errorf("%s: %w", name, err)
	}

	delete(ev.active, name)
	ev.done[name] = true

	return nil
}

func (ev *evaluator) block(scope *fileScope, body []*stmt) error {
	for _, node := range body {
		if err := ev.ctx.Err(); err != nil {
			return diagnose(node.Pos, err)
		}

		if err := ev.stmt(scope, node); err != nil {
			return diagnose(node.Pos, err)
		}
	}

	return nil
}

func (ev *evaluator) stmt(scope *fileScope, node *stmt) error {
	switch {
	case node.Return != nil:
		if node.Return.Value == nil {
			return returnSignal{pos: node.Pos}
		}

		value, err := ev.value(scope, node.Return.Value)
		if err != nil {
			return err
		}

		switch v := value.(type) {
		case nil:
			return returnSignal{pos: node.Pos}
		case error:
			return returnSignal{pos: node.Pos, value: v}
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
	case node.IncDec != nil:
		return ev.incDec(scope, node.IncDec)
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
	if err := ev.ctx.Err(); err != nil {
		return false, err
	}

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

func (ev *evaluator) resolveTarget(scope *fileScope, node *target) (reference, error) {
	ref := reference{
		scope: scope,
		pos:   node.Pos,
		root:  node.Root,
	}

	if len(node.Ops) == 0 {
		return ref, nil
	}

	base, ok := scope.lookup(node.Root)
	if !ok {
		return reference{}, diagnose(node.Pos, fmt.Errorf("undefined name %q", node.Root))
	}

	for i, op := range node.Ops {
		if i == len(node.Ops)-1 {
			ref.base = base
			ref.last = op
			ref.pos = op.Pos

			if op.Index != nil {
				key, err := ev.value(scope, op.Index)
				if err != nil {
					return reference{}, err
				}

				ref.key = key
			}

			return ref, nil
		}

		next, err := ev.step(scope, base, op)
		if err != nil {
			return reference{}, diagnose(op.Pos, err)
		}

		base = next
	}

	return ref, nil
}

func (ev *evaluator) referenceValue(ref reference) (any, error) {
	if ref.last == nil {
		value, ok := ref.scope.lookup(ref.root)
		if !ok {
			return nil, diagnose(ref.pos, fmt.Errorf("undefined name %q", ref.root))
		}

		return value, nil
	}

	if ref.last.Index != nil {
		value, err := ev.readIndex(ref.base, ref.key)
		if err != nil {
			return nil, diagnose(ref.pos, err)
		}

		return value, nil
	}

	value, err := ev.member(ref.base, ref.last.Field)
	if err != nil {
		return nil, diagnose(ref.pos, err)
	}

	return value, nil
}

func (ev *evaluator) writeReference(ref reference, value any) error {
	if ref.last == nil {
		ref.scope.assign(ref.root, value)

		return nil
	}

	if ref.last.Index != nil {
		return diagnose(ref.pos, ev.writeIndex(ref.base, ref.key, value))
	}

	return diagnose(ref.pos, ev.writeMember(ref.base, ref.last.Field, value))
}

func (ev *evaluator) assignReference(ref reference, operator string, value any) error {
	if operator == "=" {
		return ev.writeReference(ref, value)
	}

	current, err := ev.referenceValue(ref)
	if err != nil {
		return err
	}

	result, err := ev.binary(operator, current, value)
	if err != nil {
		return diagnose(ref.pos, err)
	}

	return ev.writeReference(ref, result)
}

func (ev *evaluator) assign(scope *fileScope, node *assignStmt) error {
	if len(node.Targets) == 1 {
		ref, err := ev.resolveTarget(scope, node.Targets[0])
		if err != nil {
			return err
		}

		values, err := ev.expr(scope, node.Value)
		if err != nil {
			return err
		}

		if len(values) != 1 {
			return fmt.Errorf("assignment expects 1 values, got %d", len(values))
		}

		return ev.assignReference(ref, node.Op, values[0])
	}

	refs := make([]reference, len(node.Targets))

	for i, lvalue := range node.Targets {
		ref, err := ev.resolveTarget(scope, lvalue)
		if err != nil {
			return err
		}

		refs[i] = ref
	}

	values, err := ev.expr(scope, node.Value)
	if err != nil {
		return err
	}

	if len(values) != len(refs) {
		return fmt.Errorf("assignment expects %d values, got %d", len(refs), len(values))
	}

	for i, ref := range refs {
		if err = ev.assignReference(ref, node.Op, values[i]); err != nil {
			return err
		}
	}

	return nil
}

func (ev *evaluator) incDec(scope *fileScope, node *incDecStmt) error {
	ref, err := ev.resolveTarget(scope, node.Target)
	if err != nil {
		return err
	}

	current, err := ev.referenceValue(ref)
	if err != nil {
		return err
	}

	result, err := ev.binary("+", current, node.Delta)
	if err != nil {
		return diagnose(ref.pos, err)
	}

	return ev.writeReference(ref, result)
}

func (ev *evaluator) freeze() {
	for _, closure := range ev.closures {
		closure.freeze()
	}
}

func (p *Program) configure(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	ev := newEvaluatorContext(p, ctx)
	err := ev.file(p.entry)

	if signal, ok := errors.AsType[returnSignal](err); ok {
		if signal.value == nil {
			ev.freeze()

			return nil
		}

		failure, ok := signal.value.(error)
		if !ok {
			return fmt.Errorf("%s: return expects an error or null, got %T", signal.pos, signal.value)
		}

		return fmt.Errorf("%s: %w", signal.pos, failure)
	}

	if err != nil {
		return err
	}

	ev.freeze()

	return nil
}

// ConfigureContext executes the entry file and its imports in dependency order.
// Configuration stops when ctx is cancelled between statements or loop
// iterations. A nil ctx is treated as context.Background(). On failure, module
// state may be partially initialized.
func (p *Program) ConfigureContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	p.configureMtx.Lock()
	defer p.configureMtx.Unlock()

	if p.configured {
		return fmt.Errorf("program is already configured")
	}

	p.configured = true

	return p.configure(ctx)
}

// Configure executes the entry file and its imports in dependency order.
// It returns nil when configuration completes or when it returns successfully.
// Configure may be called once per Program.
func (p *Program) Configure() error {
	return p.ConfigureContext(context.Background())
}
