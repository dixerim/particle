package particle

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

func (ev *evaluator) value(scope *fileScope, node expr) (any, error) {
	values, err := ev.expr(scope, node)
	if err != nil {
		return nil, err
	}

	if len(values) != 1 {
		return nil, diagnose(node.position(), fmt.Errorf("expected one value, got %d", len(values)))
	}

	return values[0], nil
}

func (ev *evaluator) literal(node *literalExpr) (any, error) {
	switch node.Kind {
	case literalNull:
		return nil, nil
	case literalBool:
		return node.Value == "true", nil
	case literalString:
		return node.Value, nil
	case literalNumber:
		if strings.ContainsRune(node.Value, '.') {
			value, err := strconv.ParseFloat(node.Value, 64)
			if err != nil {
				return nil, err
			}

			return value, nil
		}

		value, err := strconv.ParseInt(node.Value, 10, 64)
		if err != nil {
			return nil, err
		}

		return value, nil
	default:
		return nil, fmt.Errorf("unsupported literal")
	}
}

func (ev *evaluator) expr(scope *fileScope, node expr) ([]any, error) {
	values, err := ev.eval(scope, node)
	if err != nil {
		return nil, diagnose(node.position(), err)
	}

	return values, nil
}

func (ev *evaluator) eval(scope *fileScope, node expr) ([]any, error) {
	switch n := node.(type) {
	case *literalExpr:
		value, err := ev.literal(n)
		if err != nil {
			return nil, err
		}

		return []any{value}, nil
	case *identExpr:
		value, ok := scope.lookup(n.Name)
		if !ok {
			return nil, fmt.Errorf("undefined name %q", n.Name)
		}

		return []any{value}, nil
	case *unaryExpr:
		value, err := ev.value(scope, n.Value)
		if err != nil {
			return nil, err
		}

		if n.Op == "!" {
			return []any{!truthy(value)}, nil
		}

		switch v := value.(type) {
		case int64:
			return []any{-v}, nil
		case float64:
			return []any{-v}, nil
		default:
			return nil, fmt.Errorf("cannot negate %T", v)
		}
	case *binaryExpr:
		return ev.binaryExpr(scope, n)
	case *callExpr:
		return ev.callExpr(scope, n)
	case *indexExpr:
		base, err := ev.value(scope, n.Target)
		if err != nil {
			return nil, err
		}

		index, err := ev.value(scope, n.Index)
		if err != nil {
			return nil, err
		}

		value, err := ev.readIndex(base, index)
		if err != nil {
			return nil, err
		}

		return []any{value}, nil
	case *fieldExpr:
		return ev.fieldExpr(scope, n)
	case *funcExpr:
		return ev.closure(scope, n)
	case *arrayExpr:
		items := make([]any, len(n.Values))
		for i, item := range n.Values {
			value, err := ev.value(scope, item)
			if err != nil {
				return nil, err
			}

			items[i] = value
		}

		return []any{&Array{items: items}}, nil
	case *mapExpr:
		items := make(map[string]any, len(n.Entries))
		for _, entry := range n.Entries {
			key, err := ev.value(scope, entry.Key)
			if err != nil {
				return nil, err
			}

			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("map key must be a string, got %T", key)
			}

			value, err := ev.value(scope, entry.Value)
			if err != nil {
				return nil, err
			}

			items[name] = value
		}

		return []any{&Map{items: items}}, nil
	default:
		return nil, fmt.Errorf("unsupported expression %T", node)
	}
}

func (ev *evaluator) closure(scope *fileScope, node *funcExpr) ([]any, error) {
	captured := make(map[string]any, len(node.Free))
	for _, name := range node.Free {
		value, ok := scope.lookup(name)
		if !ok {
			return nil, fmt.Errorf("undefined name %q", name)
		}

		captured[name] = value
	}

	var imported map[string]map[string]any

	if len(node.FreeImports) != 0 {
		imported = make(map[string]map[string]any)
	}

	for _, ref := range node.FreeImports {
		members := imported[ref.Alias]
		if members == nil {
			members = make(map[string]any)
			imported[ref.Alias] = members
		}

		value, ok := scope.importMember(ref.Alias, ref.Name)
		if !ok {
			return nil, fmt.Errorf("%s.%s is not assigned", ref.Alias, ref.Name)
		}

		members[ref.Name] = value
	}

	closure := &Closure{
		program:  ev.program,
		node:     node,
		captured: captured,
		imports:  imported,
	}

	ev.closures = append(ev.closures, closure)

	return []any{closure}, nil
}

func (ev *evaluator) binaryExpr(scope *fileScope, node *binaryExpr) ([]any, error) {
	switch node.Op {
	case "&&":
		left, err := ev.value(scope, node.Left)
		if err != nil {
			return nil, err
		}

		if !truthy(left) {
			return []any{false}, nil
		}

		right, err := ev.value(scope, node.Right)
		if err != nil {
			return nil, err
		}

		return []any{truthy(right)}, nil
	case "||":
		left, err := ev.value(scope, node.Left)
		if err != nil {
			return nil, err
		}

		if truthy(left) {
			return []any{true}, nil
		}

		right, err := ev.value(scope, node.Right)
		if err != nil {
			return nil, err
		}

		return []any{truthy(right)}, nil
	}

	left, err := ev.value(scope, node.Left)
	if err != nil {
		return nil, err
	}

	right, err := ev.value(scope, node.Right)
	if err != nil {
		return nil, err
	}

	value, err := ev.binary(node.Op, left, right)
	if err != nil {
		return nil, err
	}

	return []any{value}, nil
}

func (ev *evaluator) binary(operator string, left, right any) (any, error) {
	switch operator {
	case "+", "-", "*", "/", "%":
		return ev.arithmetic(operator, left, right)
	case "==":
		return ev.equal(left, right)
	case "!=":
		result, err := ev.equal(left, right)
		if err != nil {
			return nil, err
		}

		return !result, nil
	case "<", "<=", ">", ">=":
		return ev.compare(operator, left, right)
	default:
		return nil, fmt.Errorf("unsupported operator %q", operator)
	}
}

func (ev *evaluator) numeric(value any) (float64, bool) {
	switch v := value.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	default:
		return 0, false
	}
}

func (ev *evaluator) arithmetic(operator string, left, right any) (any, error) {
	if operator == "+" {
		if l, ok := left.(string); ok {
			r, ok := right.(string)
			if !ok {
				return nil, fmt.Errorf("cannot add %T and %T", left, right)
			}

			return l + r, nil
		}
	}

	leftInteger, leftIsInteger := left.(int64)
	rightInteger, rightIsInteger := right.(int64)

	if leftIsInteger && rightIsInteger {
		switch operator {
		case "+":
			return leftInteger + rightInteger, nil
		case "-":
			return leftInteger - rightInteger, nil
		case "*":
			return leftInteger * rightInteger, nil
		case "/":
			if rightInteger == 0 {
				return nil, fmt.Errorf("division by zero")
			}

			return leftInteger / rightInteger, nil
		case "%":
			if rightInteger == 0 {
				return nil, fmt.Errorf("remainder by zero")
			}

			return leftInteger % rightInteger, nil
		}

		return nil, fmt.Errorf("unsupported operator %q", operator)
	}

	leftFloat, leftIsNumber := ev.numeric(left)
	rightFloat, rightIsNumber := ev.numeric(right)

	if !leftIsNumber || !rightIsNumber {
		if operator == "+" {
			return nil, fmt.Errorf("cannot add %T and %T", left, right)
		}

		return nil, fmt.Errorf("cannot apply %q to %T and %T", operator, left, right)
	}

	switch operator {
	case "+":
		return leftFloat + rightFloat, nil
	case "-":
		return leftFloat - rightFloat, nil
	case "*":
		return leftFloat * rightFloat, nil
	case "/":
		if rightFloat == 0 {
			return nil, fmt.Errorf("division by zero")
		}

		return leftFloat / rightFloat, nil
	case "%":
		return nil, fmt.Errorf("remainder requires integer operands")
	}

	return nil, fmt.Errorf("unsupported operator %q", operator)
}

func (ev *evaluator) compare(operator string, left, right any) (any, error) {
	leftInteger, leftIsInteger := left.(int64)
	rightInteger, rightIsInteger := right.(int64)

	if leftIsInteger && rightIsInteger {
		switch operator {
		case "<":
			return leftInteger < rightInteger, nil
		case "<=":
			return leftInteger <= rightInteger, nil
		case ">":
			return leftInteger > rightInteger, nil
		case ">=":
			return leftInteger >= rightInteger, nil
		}
	}

	leftFloat, leftIsNumber := ev.numeric(left)
	rightFloat, rightIsNumber := ev.numeric(right)

	if !leftIsNumber || !rightIsNumber {
		return nil, fmt.Errorf("cannot compare %T and %T", left, right)
	}

	switch operator {
	case "<":
		return leftFloat < rightFloat, nil
	case "<=":
		return leftFloat <= rightFloat, nil
	case ">":
		return leftFloat > rightFloat, nil
	case ">=":
		return leftFloat >= rightFloat, nil
	}

	return nil, fmt.Errorf("unsupported operator %q", operator)
}

func (ev *evaluator) equal(left, right any) (bool, error) {
	if left == nil || right == nil {
		return left == nil && right == nil, nil
	}

	switch l := left.(type) {
	case int64:
		switch r := right.(type) {
		case int64:
			return l == r, nil
		case float64:
			return float64(l) == r, nil
		}
	case float64:
		switch r := right.(type) {
		case int64:
			return l == float64(r), nil
		case float64:
			return l == r, nil
		}
	case bool:
		r, ok := right.(bool)

		return ok && l == r, nil
	case string:
		r, ok := right.(string)

		return ok && l == r, nil
	case *Array:
		r, ok := right.(*Array)

		return ok && l == r, nil
	case *Map:
		r, ok := right.(*Map)

		return ok && l == r, nil
	}

	leftType := reflect.TypeOf(left)
	if leftType != reflect.TypeOf(right) {
		return false, nil
	}

	if !leftType.Comparable() {
		return false, fmt.Errorf("cannot compare %T values", left)
	}

	return left == right, nil
}

func (ev *evaluator) callExpr(scope *fileScope, node *callExpr) ([]any, error) {
	if callee, ok := node.Callee.(*identExpr); ok && callee.Name == "module" {
		if len(node.Args) != 1 {
			return nil, fmt.Errorf("module expects one string literal")
		}

		argument, err := ev.value(scope, node.Args[0])
		if err != nil {
			return nil, err
		}

		name, ok := argument.(string)
		if !ok {
			return nil, fmt.Errorf("module name must be a string")
		}

		module, ok := ev.program.modules[name]
		if !ok {
			return nil, fmt.Errorf("module %q is not registered", name)
		}

		return []any{module}, nil
	}

	callee, err := ev.value(scope, node.Callee)
	if err != nil {
		return nil, err
	}

	arguments := make([]any, len(node.Args))
	for i, argument := range node.Args {
		arguments[i], err = ev.value(scope, argument)
		if err != nil {
			return nil, err
		}
	}

	callable, ok := callee.(Callable)
	if !ok {
		return nil, fmt.Errorf("%T is not callable", callee)
	}

	values, err := CallWithContext(ev.ctx, callable, arguments...)
	if err != nil {
		return nil, err
	}

	return values, nil
}

func (ev *evaluator) fieldExpr(scope *fileScope, node *fieldExpr) ([]any, error) {
	if alias, ok := node.Target.(*identExpr); ok {
		if imported, ok := scope.imports[alias.Name]; ok {
			value, ok := imported.vars[node.Name]
			if !ok {
				return nil, fmt.Errorf("%s.%s is not assigned", alias.Name, node.Name)
			}

			return []any{value}, nil
		}

		if members, ok := scope.capturedImports[alias.Name]; ok {
			value, ok := members[node.Name]
			if !ok {
				return nil, fmt.Errorf("%s.%s is not assigned", alias.Name, node.Name)
			}

			return []any{value}, nil
		}
	}

	base, err := ev.value(scope, node.Target)
	if err != nil {
		return nil, err
	}

	value, err := ev.member(base, node.Name)
	if err != nil {
		return nil, err
	}

	return []any{value}, nil
}

func (ev *evaluator) member(base any, name string) (any, error) {
	object, ok := base.(Object)
	if !ok {
		return nil, fmt.Errorf("cannot access member %q on %T", name, base)
	}

	value, ok := object.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("member %q is not defined", name)
	}

	return value, nil
}

func (ev *evaluator) writeMember(base any, name string, value any) error {
	object, ok := base.(MutableObject)
	if !ok {
		return fmt.Errorf("cannot assign member %q on %T", name, base)
	}

	return object.Set(name, value)
}

func (ev *evaluator) step(scope *fileScope, base any, op *targetOp) (any, error) {
	if op.Index == nil {
		return ev.member(base, op.Field)
	}

	index, err := ev.value(scope, op.Index)
	if err != nil {
		return nil, err
	}

	return ev.readIndex(base, index)
}

func (ev *evaluator) readIndex(base, key any) (any, error) {
	switch container := base.(type) {
	case *Array:
		index, err := ev.arrayIndex(key)
		if err != nil {
			return nil, err
		}

		return container.Get(index)
	case *Map:
		name, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("map key must be a string, got %T", key)
		}

		return container.Get(name), nil
	default:
		return nil, fmt.Errorf("cannot index %T", base)
	}
}

func (ev *evaluator) writeIndex(base, key, value any) error {
	switch container := base.(type) {
	case *Array:
		index, err := ev.arrayIndex(key)
		if err != nil {
			return err
		}

		return container.Set(index, value)
	case *Map:
		name, ok := key.(string)
		if !ok {
			return fmt.Errorf("map key must be a string, got %T", key)
		}

		return container.Set(name, value)
	default:
		return fmt.Errorf("cannot assign to index of %T", base)
	}
}

func (ev *evaluator) arrayIndex(value any) (int, error) {
	switch index := value.(type) {
	case int64:
		if index < int64(math.MinInt) || index > int64(math.MaxInt) {
			return 0, fmt.Errorf("array index %d is out of range", index)
		}

		return int(index), nil
	case float64:
		if math.Trunc(index) != index {
			return 0, fmt.Errorf("array index must be an integer")
		}

		if index < float64(math.MinInt) || index > float64(math.MaxInt) {
			return 0, fmt.Errorf("array index %v is out of range", index)
		}

		return int(index), nil
	default:
		return 0, fmt.Errorf("array index must be a number, got %T", value)
	}
}
