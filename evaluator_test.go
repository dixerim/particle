package particle

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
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
			return fmt.Errorf("items must be an array, got %T", value)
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

type hostFailure struct {
	message string
	cause   error
}

func (f *hostFailure) Error() string {
	return f.message
}

func (f *hostFailure) Unwrap() error {
	return f.cause
}

type nonComparable struct {
	Items []any
}

type collectionSink struct {
	values []any
}

func (s *collectionSink) Call(args ...any) ([]any, error) {
	s.values = append(s.values, args...)

	return nil, nil
}

type evaluatorHost struct {
	recorded  []any
	callbacks []Callable
	object    *evaluatorObject
	failure   error
	count     int64
	sink      *collectionSink
}

func newEvaluatorHost() *evaluatorHost {
	return &evaluatorHost{
		object: &evaluatorObject{
			Items: NewArray([]any{int64(0), int64(0)}),
		},
		failure: errors.New("host failure"),
		sink:    &collectionSink{},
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
	case "Counter":
		return HostFunc(func(args ...any) ([]any, error) {
			h.count++

			return []any{h.count}, nil
		}), true
	case "Object":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{h.object}, nil
		}), true
	case "NaN":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{math.NaN()}, nil
		}), true
	case "Inf":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{math.Inf(1)}, nil
		}), true
	case "NonComparable":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{nonComparable{Items: []any{int64(1)}}}, nil
		}), true
	case "Sink":
		return h.sink, true
	case "Fail":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{"partial"}, h.failure
		}), true
	case "FailOnly":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{h.failure}, nil
		}), true
	case "FailHard":
		return hardFailCallable{}, true
	case "Register":
		return HostFunc(func(args ...any) ([]any, error) {
			callback, ok := args[0].(Callable)
			if !ok {
				return nil, fmt.Errorf("callback expected, got %T", args[0])
			}

			h.callbacks = append(h.callbacks, callback)

			return nil, nil
		}), true
	case "Invoke":
		return HostFunc(func(args ...any) ([]any, error) {
			callback, ok := args[0].(Callable)
			if !ok {
				return nil, fmt.Errorf("callback expected, got %T", args[0])
			}

			return callback.Call(args[1:]...)
		}), true
	default:
		return nil, false
	}
}

func compileTestProgram(t *testing.T, fSys fstest.MapFS, entry string, modules ...Module) (*Program, error) {
	t.Helper()

	compiler := NewCompiler()
	if err := compiler.RegisterModules(modules...); err != nil {
		t.Fatal(err)
	}

	return compiler.Compile(fSys, entry)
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

func sourceFS(source string) fstest.MapFS {
	return fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(source)},
	}
}

func closureAt(t *testing.T, host *evaluatorHost, index int) *Closure {
	t.Helper()

	if index >= len(host.callbacks) {
		t.Fatalf("expected callback %d, got %d", index, len(host.callbacks))
	}

	closure, ok := host.callbacks[index].(*Closure)
	if !ok {
		t.Fatalf("expected closure, got %T", host.callbacks[index])
	}

	return closure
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

func TestConfigureArithmetic(t *testing.T) {
	ev, err := evaluateSource(t, `
addition = 7 + 3;
subtraction = 7 - 3;
multiplication = 7 * 3;
division = 7 / 3;
negativeDivision = -7 / 3;
remainder = 7 % 3;
negativeRemainder = -7 % 3;
mixed = 7 + 0.5;
floatSubtraction = 7 - 0.5;
floatMultiplication = 1.5 * 2;
floatDivision = 7 / 2.0;
unary = -5;
floatUnary = -1.5;
doubleUnary = - -5;
precedence = 1 + 2 * 3;
parentheses = (1 + 2) * 3;
less = 1 < 2;
lessEqual = 2 <= 2;
greater = 3 > 2;
greaterEqual = 3 >= 3;
mixedComparison = 1 < 1.5;
lessEqualMixed = 1 <= 1.5;
greaterMixed = 1.5 > 1;
greaterEqualMixed = 1 >= 1.0;
comparisonPrecedence = 1 + 2 < 4;
logicalPrecedence = 1 < 2 && 3 > 2;
nullEquality = null == null;
floatEquality = 1.0 == 1;
floatFloatEquality = 1.0 == 1.0;
andShortCircuit = false && (1 / 0 == 0);
orShortCircuit = true || (1 / 0 == 0);
andFallthrough = true && true;
orFallthrough = false || true;
`, newEvaluatorHost())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		want any
	}{
		{name: "addition", want: int64(10)},
		{name: "subtraction", want: int64(4)},
		{name: "multiplication", want: int64(21)},
		{name: "division", want: int64(2)},
		{name: "negativeDivision", want: int64(-2)},
		{name: "remainder", want: int64(1)},
		{name: "negativeRemainder", want: int64(-1)},
		{name: "mixed", want: float64(7.5)},
		{name: "floatSubtraction", want: float64(6.5)},
		{name: "floatMultiplication", want: float64(3)},
		{name: "floatDivision", want: float64(3.5)},
		{name: "unary", want: int64(-5)},
		{name: "floatUnary", want: float64(-1.5)},
		{name: "doubleUnary", want: int64(5)},
		{name: "precedence", want: int64(7)},
		{name: "parentheses", want: int64(9)},
		{name: "less", want: true},
		{name: "lessEqual", want: true},
		{name: "greater", want: true},
		{name: "greaterEqual", want: true},
		{name: "mixedComparison", want: true},
		{name: "lessEqualMixed", want: true},
		{name: "greaterMixed", want: true},
		{name: "greaterEqualMixed", want: true},
		{name: "comparisonPrecedence", want: true},
		{name: "logicalPrecedence", want: true},
		{name: "nullEquality", want: true},
		{name: "floatEquality", want: true},
		{name: "floatFloatEquality", want: true},
		{name: "andShortCircuit", want: false},
		{name: "orShortCircuit", want: true},
		{name: "andFallthrough", want: true},
		{name: "orFallthrough", want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if value := variable(t, ev, test.name); !reflect.DeepEqual(value, test.want) {
				t.Fatalf("expected %#v, got %#v", test.want, value)
			}
		})
	}
}

func TestConfigureCompoundAssignment(t *testing.T) {
	host := newEvaluatorHost()

	ev, err := evaluateSource(t, `
test = module("test");
object = test.Object();
add = 1;
add += 2;
subtract = 5;
subtract -= 2;
multiply = 3;
multiply *= 4;
divide = 7;
divide /= 2;
remainder = 7;
remainder %= 4;
text = "a";
text += "b";
items = [10, 20, 30];
index = test.Counter();
items[index] += 5;
items[test.Counter()]++;
mapping = {"key": 1};
mapping["key"] += 2;
object.Value = 1;
object.Value += 4;
object.Value++;
object.Items[0] += 5;
increment = 1;
increment++;
decrement = 3;
decrement--;
floatProduct = 1.5;
floatProduct *= 2;
floatIncrement = 1.5;
floatIncrement++;
`, host)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		want any
	}{
		{name: "add", want: int64(3)},
		{name: "subtract", want: int64(3)},
		{name: "multiply", want: int64(12)},
		{name: "divide", want: int64(3)},
		{name: "remainder", want: int64(3)},
		{name: "text", want: "ab"},
		{name: "increment", want: int64(2)},
		{name: "decrement", want: int64(2)},
		{name: "floatProduct", want: float64(3)},
		{name: "floatIncrement", want: float64(2.5)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if value := variable(t, ev, test.name); !reflect.DeepEqual(value, test.want) {
				t.Fatalf("expected %#v, got %#v", test.want, value)
			}
		})
	}

	if host.count != 2 {
		t.Fatalf("expected each target index to be evaluated once, got %d", host.count)
	}

	mapping := variable(t, ev, "mapping").(*Map)
	if mapped := mapping.Get("key"); mapped != int64(3) {
		t.Fatalf("expected mapping[key] = 3, got %#v", mapped)
	}

	items := variable(t, ev, "items").(*Array)

	first, err := items.Get(0)
	if err != nil || first != int64(10) {
		t.Fatalf("expected items[0] = 10, got %#v (%v)", first, err)
	}

	second, err := items.Get(1)
	if err != nil || second != int64(25) {
		t.Fatalf("expected items[1] = 25, got %#v (%v)", second, err)
	}

	third, err := items.Get(2)
	if err != nil || third != int64(31) {
		t.Fatalf("expected items[2] = 31, got %#v (%v)", third, err)
	}

	if host.object.Value != int64(6) {
		t.Fatalf("expected object value 6, got %#v", host.object.Value)
	}

	objectItem, err := host.object.Items.Get(0)
	if err != nil || objectItem != int64(5) {
		t.Fatalf("expected object.Items[0] = 5, got %#v (%v)", objectItem, err)
	}
}

func TestClosureCompoundAssignment(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
counter = 1;
items = [1];
test = module("test");
test.Register(func() {
    counter += 2;
    counter++;
    local = [1];
    local[0]++;
    test.Record(counter, local[0]);
});
test.Register(func() {
    items[0] += 1;
});
`, host)

	closure := closureAt(t, host, 0)

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	want := []any{int64(4), int64(2), int64(4), int64(2)}
	if !reflect.DeepEqual(host.recorded, want) {
		t.Fatalf("expected %#v, got %#v", want, host.recorded)
	}

	frozen := closureAt(t, host, 1)
	if _, err := frozen.Call(); err == nil || !strings.Contains(err.Error(), "array is frozen") {
		t.Fatalf("expected frozen array error, got %v", err)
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

bumped = 0;
for index, value in [1, 2] {
    index++;
    bumped += index;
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
		{name: "bumped", want: 3},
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

func TestConfigureReturn(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;

test = module("test");
test.Record("main");
return;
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
		t.Fatalf("unexpected calls after return: %#v", host.recorded)
	}
}

func TestConfigureReturnInImport(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;
import "./other.ptc" as other;

test = module("test");
test.Record("main");
`)},
		"lib.ptc": &fstest.MapFile{Data: []byte(`
test = module("test");
test.Record("lib");
return;
test.Record("after");
`)},
		"other.ptc": &fstest.MapFile{Data: []byte(`
test = module("test");
test.Record("other");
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
		t.Fatalf("unexpected calls after return: %#v", host.recorded)
	}
}

func TestConfigureReturnNull(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Record("before");
return null;
test.Record("after");
`, host)

	if !reflect.DeepEqual(host.recorded, []any{"before"}) {
		t.Fatalf("unexpected calls after return: %#v", host.recorded)
	}
}

func TestConfigureReturnError(t *testing.T) {
	tests := []struct {
		name  string
		entry string
		lib   string
	}{
		{name: "entry", entry: `return failure;`},
		{name: "call", entry: `return test.FailOnly();`},
		{name: "nested", entry: `if true { return failure; }`},
		{name: "import", entry: `import "./lib.ptc" as lib;`, lib: `return failure;`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newEvaluatorHost()
			failure := &hostFailure{message: "configuration failed", cause: errBreak}
			host.failure = failure

			setup := `
test = module("test");
values = [1];
test.Register(func() { test.Record(values); });
partial, failure = test.Fail();
`
			after := `test.Record("after");`
			entry := setup + test.entry + after
			lib := setup + test.lib + after

			if test.lib == "" {
				lib = `Value = 1;`
			} else {
				entry = `import "./lib.ptc" as lib;` + "\ntest = module(\"test\");\n" + after
			}

			fSys := fstest.MapFS{
				"main.ptc": &fstest.MapFile{Data: []byte(entry)},
				"lib.ptc":  &fstest.MapFile{Data: []byte(lib)},
			}

			program, err := compileTestProgram(t, fSys, "main.ptc", host)
			if err != nil {
				t.Fatal(err)
			}

			err = program.Configure()

			if got, ok := errors.AsType[*hostFailure](err); !ok || got != failure {
				t.Fatalf("expected returned configuration error, got %v", err)
			}

			if !errors.Is(err, errBreak) {
				t.Fatalf("expected wrapped control sentinel, got %v", err)
			}

			if len(host.recorded) != 0 {
				t.Fatalf("unexpected effects after return: %#v", host.recorded)
			}

			if len(host.callbacks) != 1 {
				t.Fatalf("expected one registered callback, got %d", len(host.callbacks))
			}

			closure := closureAt(t, host, 0)
			values := closure.captured["values"].(*Array)
			if values.Frozen() {
				t.Fatal("failed configuration froze captured collections")
			}
		})
	}
}

func TestConfigurePropagatesCallbackReturnError(t *testing.T) {
	host := newEvaluatorHost()
	failure := &hostFailure{message: "callback failed", cause: errBreak}
	host.failure = failure

	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
partial, failure = test.Fail();
callback = func() { return failure; };
callback();
test.Record("after");
`), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	err = program.Configure()

	if got, ok := errors.AsType[*hostFailure](err); !ok || got != failure {
		t.Fatalf("expected callback return error, got %v", err)
	}

	if !errors.Is(err, errBreak) {
		t.Fatalf("expected wrapped control sentinel, got %v", err)
	}

	if len(host.recorded) != 0 {
		t.Fatalf("unexpected effects after callback return: %#v", host.recorded)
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
			name:   "invalid return type",
			source: `return 1;`,
			want:   "return expects an error or null, got int64",
		},
		{
			name:   "multiple return values",
			source: `test = module("test"); return test.Pair();`,
			want:   "expected one value, got 2",
		},
		{
			name:   "zero return values",
			source: `test = module("test"); return test.Record();`,
			want:   "expected one value, got 0",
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
			name:   "fractional array write index",
			source: `items = [1]; items[0.5] = 2;`,
			want:   "array index must be an integer",
		},
		{
			name:   "non-string map write key",
			source: `mapping = {}; mapping[1] = 2;`,
			want:   "map key must be a string",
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
			name:   "assign index on scalar",
			source: `value = 1; value[0] = 2;`,
			want:   "cannot assign to index of int64",
		},
		{
			name:   "index on scalar",
			source: `value = 1[0];`,
			want:   "cannot index int64",
		},
		{
			name:   "compound index on scalar",
			source: `value = 1; value[0] += 2;`,
			want:   "cannot index int64",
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
			name:   "integer division by zero",
			source: `value = 1 / 0;`,
			want:   "division by zero",
		},
		{
			name:   "float division by zero",
			source: `value = 1.0 / 0;`,
			want:   "division by zero",
		},
		{
			name:   "remainder by zero",
			source: `value = 1 % 0;`,
			want:   "remainder by zero",
		},
		{
			name:   "fractional remainder",
			source: `value = 1.5 % 1;`,
			want:   "remainder requires integer operands",
		},
		{
			name:   "subtract mixed types",
			source: `value = 1 - "a";`,
			want:   `cannot apply "-" to int64 and string`,
		},
		{
			name:   "multiply collections",
			source: `value = [] * 2;`,
			want:   `cannot apply "*" to *particle.Array and int64`,
		},
		{
			name:   "compare non-numbers",
			source: `value = "a" < "b";`,
			want:   "cannot compare string and string",
		},
		{
			name:   "negate string",
			source: `value = -"a";`,
			want:   "cannot negate string",
		},
		{
			name:   "string plus number",
			source: `value = "a" + 1;`,
			want:   "cannot add string and int64",
		},
		{
			name:   "string subtraction",
			source: `value = "a" - "b";`,
			want:   `cannot apply "-" to string and string`,
		},
		{
			name:   "compound add type error",
			source: `value = 1; value += "a";`,
			want:   "cannot add int64 and string",
		},
		{
			name:   "compound division by zero",
			source: `value = 1; value /= 0;`,
			want:   "division by zero",
		},
		{
			name:   "compound remainder by zero",
			source: `value = 1; value %= 0;`,
			want:   "remainder by zero",
		},
		{
			name:   "compound index out of range",
			source: `items = [1]; items[5] += 1;`,
			want:   "out of range",
		},
		{
			name:   "compound index type error",
			source: `items = [1]; items[0] += "a";`,
			want:   "cannot add int64 and string",
		},
		{
			name:   "compound missing map key",
			source: `mapping = {}; mapping["key"] += 1;`,
			want:   "cannot add <nil> and int64",
		},
		{
			name:   "compound missing field",
			source: `test = module("test"); object = test.Object(); object.Missing += 1;`,
			want:   `member "Missing" is not defined`,
		},
		{
			name:   "compound field type error",
			source: `test = module("test"); object = test.Object(); object.Value = 1; object.Value += "a";`,
			want:   "cannot add int64 and string",
		},
		{
			name:   "compound index evaluation error",
			source: `items = [1]; items[1 / 0] += 1;`,
			want:   "division by zero",
		},
		{
			name:   "compound intermediate member error",
			source: `test = module("test"); object = test.Object(); object.Missing.Field = 1;`,
			want:   `member "Missing" is not defined`,
		},
		{
			name:   "increment type error",
			source: `value = "a"; value++;`,
			want:   "cannot add string and int64",
		},
		{
			name:   "logical and left error",
			source: `value = (1 / 0) && true;`,
			want:   "division by zero",
		},
		{
			name:   "logical and right error",
			source: `value = true && (1 / 0);`,
			want:   "division by zero",
		},
		{
			name:   "logical or left error",
			source: `value = (1 / 0) || true;`,
			want:   "division by zero",
		},
		{
			name:   "logical or right error",
			source: `value = false || (1 / 0);`,
			want:   "division by zero",
		},
		{
			name:   "addition left error",
			source: `value = (1 / 0) + 1;`,
			want:   "division by zero",
		},
		{
			name:   "addition right error",
			source: `value = 1 + (1 / 0);`,
			want:   "division by zero",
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

func configureSource(t *testing.T, source string, host *evaluatorHost) *Program {
	t.Helper()

	program, err := compileTestProgram(t, sourceFS(source), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	return program
}

func TestClosureCapturesScalarAtCreation(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
value = 1;
test.Register(func() { test.Record(value); });
value = 2;
`, host)

	closure := closureAt(t, host, 0)
	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(1)}) {
		t.Fatalf("expected captured value 1, got %#v", host.recorded)
	}
}

func TestClosureCapturesCollectionByReference(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
values = [1, 2];
test.Register(func() { test.Record(values[0]); });
values[0] = 3;
`, host)

	closure := closureAt(t, host, 0)
	values := closure.captured["values"].(*Array)
	if !values.Frozen() {
		t.Fatal("expected captured array to be frozen")
	}

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(3)}) {
		t.Fatalf("expected referenced value 3, got %#v", host.recorded)
	}
}

func TestClosureCapturesLoopBindingPerIteration(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
for item in [1, 2] {
    test.Register(func() { test.Record(item); });
}
`, host)

	if len(host.callbacks) != 2 {
		t.Fatalf("expected 2 callbacks, got %d", len(host.callbacks))
	}

	for i := range host.callbacks {
		if _, err := host.callbacks[i].Call(); err != nil {
			t.Fatal(err)
		}
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(1), int64(2)}) {
		t.Fatalf("expected per-iteration captures, got %#v", host.recorded)
	}
}

func TestClosureInvocationLocals(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
value = 1;
test.Register(func() {
    local = value + 1;
    test.Record(local);
});
value = 2;
`, host)

	closure := closureAt(t, host, 0)
	if _, ok := closure.captured["local"]; ok {
		t.Fatal("local must not be captured")
	}

	for range 2 {
		if _, err := closure.Call(); err != nil {
			t.Fatal(err)
		}
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(2), int64(2)}) {
		t.Fatalf("unexpected invocation results: %#v", host.recorded)
	}
}

func TestClosureNestedCapture(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
value = 7;
test.Register(func() {
    inner = func() { test.Record(value); };
    inner();
});
`, host)

	closure := closureAt(t, host, 0)
	if !slices.Contains(closure.node.Free, "value") {
		t.Fatalf("expected outer closure to capture value, got %#v", closure.node.Free)
	}

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(7)}) {
		t.Fatalf("expected nested capture, got %#v", host.recorded)
	}
}

func TestClosureCapturesOuterLocal(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Register(func() {
    local = 5;
    inner = func() { test.Record(local); };
    inner();
});
`, host)

	closure := closureAt(t, host, 0)
	if slices.Contains(closure.node.Free, "local") {
		t.Fatalf("outer closure must not capture its own local, got %#v", closure.node.Free)
	}

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(5)}) {
		t.Fatalf("expected outer local capture, got %#v", host.recorded)
	}
}

func TestClosureCapturesOnlyReadNames(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
used = 1;
unused = 2;
test.Register(func() { test.Record(used); });
`, host)

	closure := closureAt(t, host, 0)
	if _, ok := closure.captured["unused"]; ok {
		t.Fatal("unused name must not be captured")
	}

	if _, ok := closure.captured["used"]; !ok {
		t.Fatal("used name must be captured")
	}
}

func TestClosureReturn(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Register(func() {
    test.Record("before");
    return;
    test.Record("after");
});
`, host)

	closure := closureAt(t, host, 0)
	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{"before"}) {
		t.Fatalf("expected return to stop the callback, got %#v", host.recorded)
	}
}

func TestClosureReturnError(t *testing.T) {
	host := newEvaluatorHost()
	failure := &hostFailure{message: "callback failed", cause: errBreak}
	host.failure = failure

	configureSource(t, `
test = module("test");
partial, failure = test.Fail();
test.Register(func() { return failure; });
`, host)

	closure := closureAt(t, host, 0)
	_, err := closure.Call()

	if got, ok := errors.AsType[*hostFailure](err); !ok || got != failure {
		t.Fatalf("expected callback return error, got %v", err)
	}

	if !errors.Is(err, errBreak) {
		t.Fatalf("expected wrapped control sentinel, got %v", err)
	}
}

func TestClosureFreezesCapturedCollections(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
config = {"items": [1]};
test.Register(func() { config["items"][0] = 2; });
`, host)

	closure := closureAt(t, host, 0)
	mapping := closure.captured["config"].(*Map)
	items := mapping.Get("items").(*Array)

	if !mapping.Frozen() || !items.Frozen() {
		t.Fatal("expected captured map and nested array to be frozen")
	}

	if err := mapping.Set("other", int64(1)); err == nil {
		t.Fatal("expected frozen map write error")
	}

	if _, err := closure.Call(); err == nil || !strings.Contains(err.Error(), "array is frozen") {
		t.Fatalf("expected frozen array error, got %v", err)
	}

	if value, err := items.Get(0); err != nil || value != int64(1) {
		t.Fatalf("frozen array changed: %#v (%v)", value, err)
	}
}

func TestClosureDoesNotFreezeNativeObject(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
object = test.Object();
test.Register(func() { object.Items[0] = 9; });
`, host)

	closure := closureAt(t, host, 0)
	if host.object.Items.Frozen() {
		t.Fatal("native object internals must not be frozen")
	}

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	value, err := host.object.Items.Get(0)
	if err != nil || value != int64(9) {
		t.Fatalf("expected native object mutation, got %#v (%v)", value, err)
	}
}

func TestClosureCapturesImportedMember(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;

test = module("test");
test.Register(func() { test.Record(lib.Values[0]); });
`)},
		"lib.ptc": &fstest.MapFile{Data: []byte(`
Values = [1];
`)},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	closure := closureAt(t, host, 0)
	values, ok := closure.imports["lib"]["Values"].(*Array)
	if !ok {
		t.Fatalf("expected captured import member, got %#v", closure.imports)
	}

	if !values.Frozen() {
		t.Fatal("expected captured import collection to be frozen")
	}

	if err = values.Set(0, int64(2)); err == nil || !strings.Contains(err.Error(), "array is frozen") {
		t.Fatalf("expected frozen import error, got %v", err)
	}

	if _, err = closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(1)}) {
		t.Fatalf("expected captured import value, got %#v", host.recorded)
	}
}

func TestClosureNestedCapturesImportedMember(t *testing.T) {
	host := newEvaluatorHost()

	fSys := fstest.MapFS{
		"main.ptc": &fstest.MapFile{Data: []byte(`
import "./lib.ptc" as lib;

test = module("test");
test.Register(func() {
    test.Register(func() { test.Record(lib.Values[0]); });
});
`)},
		"lib.ptc": &fstest.MapFile{Data: []byte(`
Values = [1];
`)},
	}

	program, err := compileTestProgram(t, fSys, "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	if _, err = closureAt(t, host, 0).Call(); err != nil {
		t.Fatal(err)
	}

	inner := closureAt(t, host, 1)
	if _, ok := inner.imports["lib"]["Values"].(*Array); !ok {
		t.Fatalf("expected nested captured import member, got %#v", inner.imports)
	}

	if _, err = inner.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(1)}) {
		t.Fatalf("expected nested captured import value, got %#v", host.recorded)
	}
}

func TestClosureFreezeAfterReturn(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
values = [1];
test.Register(func() { test.Record(values[0]); });
return;
`, host)

	closure := closureAt(t, host, 0)
	values := closure.captured["values"].(*Array)
	if !values.Frozen() {
		t.Fatal("expected captured collection to be frozen after return")
	}

	if _, err := closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(1)}) {
		t.Fatalf("unexpected callback result: %#v", host.recorded)
	}
}

func TestClosureInvokedByHost(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Invoke(func(value) { test.Record(value); }, "hello");
`, host)

	if !reflect.DeepEqual(host.recorded, []any{"hello"}) {
		t.Fatalf("expected host invocation, got %#v", host.recorded)
	}
}

func TestClosureArity(t *testing.T) {
	host := newEvaluatorHost()

	configureSource(t, `
test = module("test");
test.Register(func(value) { test.Record(value); });
`, host)

	closure := closureAt(t, host, 0)
	if _, err := closure.Call(); err == nil || !strings.Contains(err.Error(), "expects 1 arguments") {
		t.Fatalf("expected arity error, got %v", err)
	}
}

func TestFreezeOnlyCapturedCollections(t *testing.T) {
	host := newEvaluatorHost()

	program, err := compileTestProgram(t, sourceFS(`
test = module("test");
value = 1;
captured = [1];
uncaptured = [2];
test.Register(func() {
    value = 2;
    test.Record(value + captured[0]);
});
`), "main.ptc", host)
	if err != nil {
		t.Fatal(err)
	}

	ev := newEvaluator(program)
	if err = ev.file(program.entry); err != nil {
		t.Fatal(err)
	}

	ev.freeze()

	if value := variable(t, ev, "value"); value != int64(1) {
		t.Fatalf("invocation-local assignment changed the file: %#v", value)
	}

	if value := variable(t, ev, "captured").(*Array); !value.Frozen() {
		t.Fatal("expected captured collection to be frozen")
	}

	if value := variable(t, ev, "uncaptured").(*Array); value.Frozen() {
		t.Fatal("uncaptured collection must stay mutable")
	}

	closure := closureAt(t, host, 0)
	if _, ok := closure.captured["value"]; ok {
		t.Fatal("invocation-local name must not be captured")
	}

	if _, err = closure.Call(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(host.recorded, []any{int64(3)}) {
		t.Fatalf("unexpected callback result: %#v", host.recorded)
	}
}
