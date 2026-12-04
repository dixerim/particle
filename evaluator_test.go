package particle

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

type evaluatorObject struct {
	Value any
	Items *Array
}

func (o *evaluatorObject) Lookup(name string) (any, bool) {
	switch name {
	case "Value":
		return o.Value, true
	case "Items":
		return o.Items, true
	default:
		return nil, false
	}
}

func (o *evaluatorObject) Set(name string, value any) error {
	switch name {
	case "Value":
		o.Value = value

		return nil
	case "Items":
		items, ok := value.(*Array)
		if !ok {
			return fmt.Errorf("Items must be an array, got %T", value)
		}

		o.Items = items

		return nil
	default:
		return fmt.Errorf("unknown member %q", name)
	}
}

type hardFailCallable struct{}

func (hardFailCallable) Call(args ...any) ([]any, error) {
	return nil, errors.New("call failed")
}

type evaluatorHost struct {
	recorded []any
	object   *evaluatorObject
	failure  error
}

func newEvaluatorHost() *evaluatorHost {
	return &evaluatorHost{
		object: &evaluatorObject{
			Items: NewArray([]any{int64(0), int64(0)}),
		},
		failure: errors.New("host failure"),
	}
}

func (h *evaluatorHost) Name() string {
	return "test"
}

func (h *evaluatorHost) Lookup(name string) (any, bool) {
	switch name {
	case "Record":
		return HostFunc(func(args ...any) ([]any, error) {
			h.recorded = append(h.recorded, args...)

			return nil, nil
		}), true
	case "Echo":
		return HostFunc(func(args ...any) ([]any, error) {
			return args, nil
		}), true
	case "Pair":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{int64(1), int64(2)}, nil
		}), true
	case "Object":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{h.object}, nil
		}), true
	case "Fail":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{"partial"}, h.failure
		}), true
	case "FailHard":
		return hardFailCallable{}, true
	default:
		return nil, false
	}
}

func compileTestProgram(t *testing.T, fSys fstest.MapFS, entry string, modules ...Module) (*Program, error) {
	t.Helper()

	compiler := NewCompiler(fSys, entry)
	for _, module := range modules {
		if err := compiler.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
	}

	return compiler.Compile()
}

func evaluateSource(t *testing.T, source string, modules ...Module) (*evaluator, error) {
	t.Helper()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(source)},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc", modules...)
	if err != nil {
		return nil, err
	}

	ev := newEvaluator(program)

	return ev, ev.file(program.entry)
}

func variable(t *testing.T, ev *evaluator, name string) any {
	t.Helper()

	value, ok := ev.files["main.ptc"].lookup(name)
	if !ok {
		t.Fatalf("expected variable %q", name)
	}

	return value
}

func TestConfigureTopLevel(t *testing.T) {
	ev, err := evaluateSource(t, `
first = 1;
second = 2;
result = first + second;
`)
	if err != nil {
		t.Fatal(err)
	}

	if value := variable(t, ev, "result"); value != int64(3) {
		t.Fatalf("expected 3, got %#v", value)
	}
}

func TestConfigureExpressions(t *testing.T) {
	ev, err := evaluateSource(t, `
test = module("test");
integer = 1 + 2;
mixed = 2 + 1.5;
float = 1.5 + 2;
text = "a" + "b";
numericEquality = 1 == 1.0;
typeInequality = 1 != "1";
boolEquality = true == true;
stringEquality = "a" == "a";
arrayEquality = [1] == [1];
mapEquality = {} == {};
objectEquality = test.Object() == test.Object();
negation = !null;
andShortCircuit = false && (1 == 2);
orShortCircuit = true || (1 == 2);
arrayValue = [1, 2][1];
floatIndex = [10, 20][1.0];
mapValue = {"a": 1}["a"];
missingValue = {"a": 1}["missing"];
`, newEvaluatorHost())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		want any
	}{
		{name: "integer", want: int64(3)},
		{name: "mixed", want: float64(3.5)},
		{name: "float", want: float64(3.5)},
		{name: "text", want: "ab"},
		{name: "numericEquality", want: true},
		{name: "typeInequality", want: true},
		{name: "boolEquality", want: true},
		{name: "stringEquality", want: true},
		{name: "arrayEquality", want: false},
		{name: "mapEquality", want: false},
		{name: "objectEquality", want: true},
		{name: "negation", want: true},
		{name: "andShortCircuit", want: false},
		{name: "orShortCircuit", want: true},
		{name: "arrayValue", want: int64(2)},
		{name: "floatIndex", want: int64(20)},
		{name: "mapValue", want: int64(1)},
		{name: "missingValue", want: nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if value := variable(t, ev, test.name); !reflect.DeepEqual(value, test.want) {
				t.Fatalf("expected %#v, got %#v", test.want, value)
			}
		})
	}
}

func TestConfigureImportsExecuteBeforeImporter(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;

test = module("test");
test.Record("main");
Result = lib.Value;
`)},
		"lib.ptc": &fstest.MapFile{Data: []byte(`
test = module("test");
test.Record("lib");
Value = 7;
`)},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	ev := newEvaluator(program)
	if err = ev.file(program.entry); err != nil {
		t.Fatal(err)
	}

	if value := variable(t, ev, "Result"); value != int64(7) {
		t.Fatalf("expected 7, got %#v", value)
	}

	if !reflect.DeepEqual(host.recorded, []any{"lib", "main"}) {
		t.Fatalf("unexpected execution order: %#v", host.recorded)
	}
}

func TestConfigureAssignmentTargets(t *testing.T) {
	host := newEvaluatorHost()

	ev, err := evaluateSource(t, `
test = module("test");
object = test.Object();
object.Value = 42;
object.Items[0] = 1;
items = [1, 2];
items[0] = 5;
mapping = {};
mapping["key"] = 7;
result = object.Value + object.Items[0] + items[0] + mapping["key"];
missing = mapping["missing"];
`, host)
	if err != nil {
		t.Fatal(err)
	}

	if value := variable(t, ev, "result"); value != int64(55) {
		t.Fatalf("expected 55, got %#v", value)
	}

	if value := variable(t, ev, "missing"); value != nil {
		t.Fatalf("expected null, got %#v", value)
	}

	if host.object.Value != int64(42) {
		t.Fatalf("expected object value 42, got %#v", host.object.Value)
	}

	items := variable(t, ev, "items").(*Array)
	value, err := items.Get(0)
	if err != nil || value != int64(5) {
		t.Fatalf("expected items[0] = 5, got %#v (%v)", value, err)
	}
}

func TestConfigureMultipleAssignment(t *testing.T) {
	ev, err := evaluateSource(t, `
test = module("test");
first, second = test.Pair();
`, newEvaluatorHost())
	if err != nil {
		t.Fatal(err)
	}

	if value := variable(t, ev, "first"); value != int64(1) {
		t.Fatalf("expected 1, got %#v", value)
	}

	if value := variable(t, ev, "second"); value != int64(2) {
		t.Fatalf("expected 2, got %#v", value)
	}
}

func TestConfigureControlFlow(t *testing.T) {
	ev, err := evaluateSource(t, `
sum = 0;
for value in [1, 2, 3] {
    sum = sum + value;
}

indexSum = 0;
for index, value in [10, 20] {
    indexSum = indexSum + index;
}

mapSum = 0;
for key, value in {"a": 1, "b": 2} {
    mapSum = mapSum + value;
}

mapValues = 0;
for value in {"a": 1, "b": 2} {
    mapValues = mapValues + value;
}

filtered = 0;
for item in [1, 2, 3, 4] {
    if item == 2 {
        continue;
    }

    if item == 4 {
        break;
    }

    filtered = filtered + item;
}

branch = 0;
if false {
    branch = 1;
} else if true {
    branch = 2;
} else {
    branch = 3;
}

truthyBranch = 0;
if [] {
    truthyBranch = 1;
} else {
    truthyBranch = 2;
}
`)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		want int64
	}{
		{name: "sum", want: 6},
		{name: "indexSum", want: 1},
		{name: "mapSum", want: 3},
		{name: "mapValues", want: 3},
		{name: "filtered", want: 4},
		{name: "branch", want: 2},
		{name: "truthyBranch", want: 2},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if value := variable(t, ev, test.name); value != test.want {
				t.Fatalf("expected %d, got %#v", test.want, value)
			}
		})
	}
}

func TestConfigureLoopBindingShadowsFileVariable(t *testing.T) {
	ev, err := evaluateSource(t, `
item = 99;
for item in [1, 2] {
    seen = item;
}
after = item;
`)
	if err != nil {
		t.Fatal(err)
	}

	if value := variable(t, ev, "seen"); value != int64(2) {
		t.Fatalf("expected 2, got %#v", value)
	}

	if value := variable(t, ev, "after"); value != int64(99) {
		t.Fatalf("expected 99, got %#v", value)
	}
}

func TestConfigureHostErrorAsLastValue(t *testing.T) {
	host := newEvaluatorHost()

	ev, err := evaluateSource(t, `
test = module("test");
partial, failure = test.Fail();
`, host)
	if err != nil {
		t.Fatal(err)
	}

	if value := variable(t, ev, "partial"); value != "partial" {
		t.Fatalf("expected \"partial\", got %#v", value)
	}

	value := variable(t, ev, "failure")
	failure, ok := value.(error)
	if !ok || !errors.Is(failure, host.failure) {
		t.Fatalf("expected host error, got %#v", value)
	}
}

func TestConfigureExit(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;

test = module("test");
test.Record("main");
exit();
test.Record("after");
`)},
		"lib.ptc": &fstest.MapFile{Data: []byte(`
test = module("test");
test.Record("lib");
`)},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{"lib", "main"}) {
		t.Fatalf("unexpected calls after exit: %#v", host.recorded)
	}
}

func TestConfigureExitInImport(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;

test = module("test");
test.Record("main");
`)},
		"lib.ptc": &fstest.MapFile{Data: []byte(`
test = module("test");
test.Record("lib");
exit();
test.Record("after");
`)},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{"lib"}) {
		t.Fatalf("unexpected calls after exit: %#v", host.recorded)
	}
}

func TestConfigureErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "assignment arity",
			source: `test = module("test"); first, second = 1;`,
			want:   "assignment expects 2 values, got 1",
		},
		{
			name:   "single target multiple values",
			source: `test = module("test"); first = test.Pair();`,
			want:   "assignment expects 1 values, got 2",
		},
		{
			name:   "missing member",
			source: `test = module("test"); value = test.Missing();`,
			want:   `member "Missing" is not defined`,
		},
		{
			name:   "not callable",
			source: `value = 1; value();`,
			want:   "int64 is not callable",
		},
		{
			name:   "callbacks",
			source: `handler = func() {};`,
			want:   "callbacks are not implemented yet",
		},
		{
			name:   "call error",
			source: `test = module("test"); value = test.FailHard();`,
			want:   "call failed",
		},
		{
			name:   "multiple values in condition",
			source: `test = module("test"); if test.Pair() {}`,
			want:   "expected one value, got 2",
		},
		{
			name:   "missing object member",
			source: `test = module("test"); object = test.Object(); value = object.Missing;`,
			want:   `member "Missing" is not defined`,
		},
		{
			name:   "unknown object member assignment",
			source: `test = module("test"); object = test.Object(); object.Missing = 1;`,
			want:   `unknown member "Missing"`,
		},
		{
			name:   "array read out of range",
			source: `value = [1][1];`,
			want:   "out of range",
		},
		{
			name:   "array write out of range",
			source: `items = [1]; items[1] = 2;`,
			want:   "out of range",
		},
		{
			name:   "fractional array index",
			source: `value = [1][0.5];`,
			want:   "array index must be an integer",
		},
		{
			name:   "non-number array index",
			source: `value = [1]["0"];`,
			want:   "array index must be a number",
		},
		{
			name:   "non-string map key",
			source: `value = {}[1];`,
			want:   "map key must be a string",
		},
		{
			name:   "non-string map literal key",
			source: `value = {1: 2};`,
			want:   "map key must be a string",
		},
		{
			name:   "field on scalar",
			source: `value = 1.Field;`,
			want:   `cannot access member "Field" on int64`,
		},
		{
			name:   "assign field on scalar",
			source: `value = 1; value.Field = 2;`,
			want:   `cannot assign member "Field" on int64`,
		},
		{
			name:   "iterate scalar",
			source: `for item in 1 {}`,
			want:   "cannot iterate over int64",
		},
		{
			name:   "add mixed types",
			source: `value = 1 + "a";`,
			want:   "cannot add int64 and string",
		},
		{
			name:   "add collections",
			source: `value = [] + [];`,
			want:   "cannot add *particle.Array and *particle.Array",
		},
		{
			name: "unassigned imported name",
			source: `
import "./lib.ptc" as lib;
Result = lib.Conditional;
`,
			want: "lib.Conditional is not assigned",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(test.source)},
				"lib.ptc":  &fstest.MapFile{Data: []byte(`if false { Conditional = 1; }`)},
			}

			program, err := compileTestProgram(t, fSys, "main.ptc", newEvaluatorHost())
			if err != nil {
				t.Fatal(err)
			}

			err = program.Configure()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}
