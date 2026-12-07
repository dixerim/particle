<p align="center">
  <img src="https://raw.githubusercontent.com/dixerim/particle/main/icon/particle.svg" width="180" alt="Particle logo">
</p>

<h1 align="center">Particle</h1>

<p align="center"><strong>Configure. Connect. React.</strong></p>

<p align="center">An embeddable configuration language for event-driven servers.</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/dixerim/particle"><img src="https://pkg.go.dev/badge/github.com/dixerim/particle.svg" alt="Go Reference"></a>
</p>

Particle is an extensible configuration language for event-driven servers. A
Particle script configures native modules, wires them together, and registers
event handlers. The language itself defines no standard modules; modules are
provided by the embedding environment.

Particle is not a general-purpose programming language and has no autonomous
runtime or event loop: a script is parsed into execution units that the Go host
runs. During configuration it builds module state and registers callbacks;
afterwards modules invoke those callbacks through the evaluator.

Once configuration ends, the compiled program and the language collections
reachable from captured environments are recursively frozen and read-only.
Native objects are not frozen recursively; their internal state is the
responsibility of the Go modules that expose them. Callback invocations use
private frames and do not share evaluator state, so they can be called
concurrently from many goroutines without a global VM lock. Mutable runtime
state belongs to modules, which own their synchronization. Concurrency, process
lifetime, and scheduling are host concerns, not language concerns.

See [`testdata/e2e/main.ptc`](testdata/e2e/main.ptc) for the complete
end-to-end configuration fixture. See [`example/http`](example/http) for a
runnable HTTP message service configured by Particle, and
[`example/hotreload`](example/hotreload) for a server that reconfigures its
routes when the script changes. The examples are demonstrations for host
integration; they are not part of the supported compatibility surface.

## Install

Requires Go 1.27 or newer.

```sh
go get github.com/dixerim/particle
```

## Contents

- [Install](#install)
- [Source files](#source-files)
- [Statements](#statements)
- [Values](#values)
- [Truthiness](#truthiness)
- [Operators](#operators)
- [Variables and assignment](#variables-and-assignment)
- [Control flow](#control-flow)
- [Callbacks](#callbacks)
- [Arrays and maps](#arrays-and-maps)
- [Imports and visibility](#imports-and-visibility)
- [Access](#access)
- [Errors](#errors)
- [Diagnostics](#diagnostics)
- [Execution model](#execution-model)
- [Native modules](#native-modules)
- [Grammar](#grammar)
- [Open questions](#open-questions)
- [Development](#development)

## Source files

A Particle script consists of one or more UTF-8 files with the `.ptc`
extension. The entry file is parsed into execution units; there is no `main`
function.

`//` starts a line comment; only line comments are defined:

```ptc
// one line
name = "value"; // end of line
```

Whitespace separates tokens and is otherwise insignificant.

Identifiers are case-sensitive and match `[A-Za-z_][A-Za-z0-9_]*`. Keywords are
`import`, `as`, `if`, `else`, `for`, `in`, `return`, `break`, `continue`,
`func`, `true`, `false`, and `null`. The built-in function `module` is not a
keyword; it must be called directly with a string literal and cannot be
shadowed.

## Statements

`;` terminates simple statements and declarations, as in C++:

```ptc
log = module("log");
log.Info("started");
```

Block statements (`if`, `for`) do not take a semicolon after the closing brace:

```ptc
if err {
    log.Error(err);
    return err;
}
```

A `func` literal is an expression, not a statement, so a simple statement that
contains one still ends with `;`:

```ptc
handler = func(request, response) {
    response.Json({"ok": true});
};
```

Postfix increment and decrement are statements as well:

```ptc
attempts++;
remaining--;
```

## Values

| Type          | Examples                            | Notes                                      |
|---------------|-------------------------------------|--------------------------------------------|
| `null`        | `null`                              | absence of a value; falsey                 |
| `bool`        | `true`, `false`                     |                                            |
| number        | `0`, `42`, `3.14`                   | decimal integers and floats |
| string        | `"hello"`                           | UTF-8; escaped or raw                      |
| array         | `[1, 2, 3]`                         | ordered; mutable or frozen                 |
| map           | `{"a": 1, "b": 2}`                  | key/value; mutable or frozen               |
| callback      | `func(x) { ... }`                   | passed to native modules                   |
| error         | returned by fallible module methods | truthy when non-`null`                     |
| native object | `mysql.LegacyDB`, `httpServer`      | returned by native modules                 |

Arrays, maps, and native objects use reference semantics.
Assigning an array or map copies the reference, not the contents. Scalars are
immutable.

There is one array type and one map type. A collection is either mutable or
frozen. See [Collection state](#collection-state).

Data-model details such as numeric width, map key equality, iteration order, and
error representation come from the Go values exposed by modules. Particle does
not redefine them.

Integer arithmetic uses two's-complement semantics: `int64` overflow wraps,
including `MinInt64 / -1` and negation of `MinInt64`. Mixed integer/float
operations and comparisons convert the integer to `float64`, so values above
2^53 may lose precision. `NaN` and infinities can only enter from a native
module; `NaN` is truthy, never equal to itself, and ordered comparisons with it
are false.

`==` and `!=` compare arrays and maps by reference. Native objects use Go `==`
when their types are comparable; comparing a non-comparable native object is an
evaluation error. Values of different types are not equal, except that `int64`
and `float64` numbers may compare equal.

When a value crosses a native module boundary, the runtime bridges it. Go
integers and floats become Particle numbers, slices become arrays, string-keyed
maps become maps, errors stay errors, and other Go values become native objects.
`HostFunc` copies arrays and maps across the boundary; native objects are passed
by reference. A module that needs raw Particle values can implement `Callable`
directly; such a method receives the original values and is responsible for
their lifetime. A Go function may also return an `error` as its last result; the
runtime exposes it to the script as the last value, with `null` meaning no
error.

Trailing commas are allowed in array literals, map literals, and call argument
lists:

```ptc
values = [1, 2, 3,];
config = {"host": "localhost", "port": 5432,};
```

### String literals

Ordinary strings are double-quoted and support a small escape set:

```ptc
text = "line\nnext";
quote = "say \"hello\"";
```

Supported escapes are `\\`, `\"`, `\n`, `\r`, and `\t`. Any other escape is
a compile-time error, and a newline inside a double-quoted string is also an
error. All other characters are taken literally; source files are UTF-8.
Unterminated strings are compile-time errors.

Raw strings are written with backticks. They have no escapes and may span
multiple lines:

```ptc
path = `C:\logs\app.log`;
query = `SELECT * FROM gateways WHERE name = 'O''Reilly'`;
```

A raw string ends at the next backtick, so a backtick itself cannot appear
inside it.

There is no string interpolation. Use `+` to concatenate and formatting
functions such as `strings.Printf` or `log.Infof` for formatting. `%` has no
special meaning inside a string literal.

## Truthiness

Particle supports implicit boolean evaluation. Empty values are considered
`false`, while non-empty values are considered `true`.

| Value                    | Boolean evaluation |
|--------------------------|--------------------|
| `null`                   | `false`            |
| `false`                  | `false`            |
| `true`                   | `true`             |
| Zero number (`0`, `0.0`) | `false`            |
| Non-zero number          | `true`             |
| Empty string (`""`)      | `false`            |
| Non-empty string         | `true`             |
| Empty array (`[]`)       | `false`            |
| Non-empty array          | `true`             |
| Empty map (`{}`)         | `false`            |
| Non-empty map            | `true`             |
| Non-null error           | `true`             |
| Non-null native object   | `true`             |
| Callback                 | `true`             |

These rules apply consistently to conditional statements and logical operators (`!`, `&&`, `||`).

```ptc
if err {
    log.Error(err);
    return err;
}

if !rows {
    log.Info("No records found");
    return;
}

if request.Body {
    process(request.Body);
}
```

Implicit boolean evaluation does not affect explicit equality comparisons (`==`,
`!=`). Values of different types are not considered equal merely because they
have the same boolean evaluation. For example, `0`, `""`, `[]`, and `null` all
evaluate to `false`, but are not equal to each other.

## Operators

The operator set is intentionally small:

| Precedence  | Operators            | Notes                                          |
|-------------|----------------------|------------------------------------------------|
| 1 (highest) | `()`, `[]`, `.`      | call, index, field/method                      |
| 2           | `!`, unary `-`       | logical not, numeric negation                  |
| 3           | `*`, `/`, `%`        | numeric multiply, divide, integer remainder    |
| 4           | `+`, `-`             | numeric addition or string concatenation; subtraction |
| 5           | `<`, `<=`, `>`, `>=` | numeric ordering                               |
| 6           | `==`, `!=`           | strict; different types are not equal          |
| 7           | `&&`                 | short-circuit                                  |
| 8 (lowest)  | `\|\|`               | short-circuit                                  |

Parentheses group expressions. `+` requires both operands to be numbers or both
to be strings; mixed types are an error. `-`, `*`, `/`, and `%` require numbers,
and ordering comparisons require numbers; other operand types are evaluation
errors.

`int64` and `float64` operands may be mixed. Integer arithmetic produces an
`int64`; if either operand is a `float64`, the result is a `float64`. Integer
division truncates toward zero, while mixed or floating-point division produces
a floating-point result. Division and integer remainder by zero are evaluation
errors. `%` requires integer operands.

Operands and call arguments are evaluated left to right; map literal entries
evaluate key then value. `&&` and `||` short-circuit. In an assignment, target
locations are evaluated before the right-hand side; compound assignment reads
the current value after the right-hand side and writes once.

Assignment is a statement, not an expression, so `a = b = c;` is not valid.
Compound assignment (`+=`, `-=`, `*=`, `/=`, `%=`) and postfix `++`/`--` are also
statements, not expressions. A compound assignment has exactly one target; `+=`
follows `+` semantics, so it also concatenates strings. The target of a compound
assignment or increment/decrement is evaluated once.

## Variables and assignment

A simple assignment is:

```ptc
name = "particle";
```

Multiple assignment is used for module methods that return more than one value:

```ptc
rows, err = mysql.LegacyDB.Query("SELECT * FROM gateways");
```

Assignment targets can be identifiers, indexes, or fields:

```ptc
smppGateways[row["gateway_name"]] = smpp.Client({...});
response.Status = http.BadRequest;
```

The left-hand side must start with an identifier and may continue with any
chain of indexes and fields: `x`, `arr[i]`, `map["key"]`, `obj.Field`,
`obj.Field[i].name`. Calls, literals, and arbitrary expressions are not valid
assignment targets. Compound assignment and postfix `++`/`--` reuse the same
target rules and require the target to be defined before use.

`map[key] = value` inserts a new key or updates an existing one. `array[i] =
value` requires an existing index; out-of-range assignment is an error.

A source file is a namespace. Within the current file, `x = ...` creates `x` if
it does not exist, or assigns to it if it does. Every name in the current file is
writable from that file during the configuration phase. Inside a callback,
captured names are read-only; see [Callbacks](#callbacks).

Names from another source file follow the visibility rules: private (lowercase)
names are not visible at all, and public (uppercase) names are visible through
the namespace but read-only. There is no separate scope model beyond this.

```ptc
import "./database/postgres.ptc" as postgres;

rows, err = postgres.DeliveryDB.Query("..."); // read: ok
postgres.DeliveryDB = ...;                    // error: imported names are read-only
```

Reading a name that is not declared in the current file, captured from an
enclosing callback, or reached through an import namespace is a compile-time
error. A callback-local name must be assigned before it is read.

## Control flow

### if

```ptc
if err {
    log.Error(err);
    return err;
} else if !rows {
    log.Info("No records found");
} else {
    log.Info("ok");
}
```

Braces are required. Parentheses around the condition are optional.

### for

`for` iterates arrays and maps. The number of bindings decides their meaning;
the container type decides what the first binding contains:

| Form                  | Array                     | Map         |
|-----------------------|---------------------------|-------------|
| `for value in x`      | element                   | value       |
| `for key, value in x` | index (0-based) + element | key + value |

With one binding the binding is always the value, for both arrays and maps.
Particle does not check for unused variables, so `_` is unnecessary: ignore the
binding you do not need.

```ptc
for row in rows { ... }                // value
for index, row in rows { ... }         // index + value
for name, gateway in gateways { ... }  // key + value

// Keys only: the value binding is intentionally ignored.
for name, gateway in gateways {
    log.Info("gateway: %s", [name]);
}
```

`break;` exits the nearest enclosing `for` loop. `continue;` skips the rest of
the current iteration and starts the next one. Both are valid only inside a
`for`; using them elsewhere is a compile error.

```ptc
for row in rows {
    if row["status"] == "disabled" {
        continue;
    }

    if row["gateway_name"] == target {
        break;
    }

    ...
}
```

Labels are not defined: `break` and `continue` always affect the nearest loop.

### return

`return;` and `return null;` end the current configuration or callback
successfully. `return expression;` evaluates exactly one value, which must be
`null` or an `error`. A non-null error is returned to the Go host through
`Program.Configure()` or `Callable.Call()`; the original error remains available
through `errors.Is` and `errors.AsType`.

A return in an imported file ends the whole configuration phase, including its
importers. A return in a callback ends only that invocation.

```ptc
err = mysql.LegacyDB.Exec("...");
if err {
    log.Error(err);
    return err;
}

httpServer.On(http.POST, func(request, response) {
    response.Json({"ok": true});
    return;
});
```

## Callbacks

Functions are used as callbacks passed to native modules:

```ptc
httpServer.On(http.POST, func(request, response) {
    log.Info("request body: %s", [request.Body]);
    response.Json({"ok": true});
});
```

A callback receives its parameters from the module. When the `func` literal is
created, it captures the free variables it reads from the file:

- scalars are copied by value;
- arrays, maps, and native objects are copied as references;
- names assigned inside the callback are local to each invocation and do not
  affect the file or other invocations;
- a free variable must be defined before the callback literal;
- a callback-local name must be assigned before it is read.

This is what makes callbacks safe as runtime objects: they carry a small
captured environment, not a live reference to the whole file namespace. When
configuration ends, captured language collections are recursively frozen;
native objects are not frozen. A module stores a Go adapter that calls the
evaluator with the callback object; Go itself does not interpret Particle code.

```ptc
httpServer.On(http.POST, func(request, response) {
    msg, err = json.Decode(request.Body); // msg and err are invocation-local
    ...
});
```

`log`, `smppGateways`, `postgres.DeliveryDB`, and other file-level handles are
captured by reference when the callback is created.

Inside a callback, captured language collections are frozen: writes to captured
map entries and array elements are errors. Parameters and invocation-local
names are writable. Collections created inside the callback are mutable and
belong to that invocation.

Native objects are not frozen by the language. Their methods and fields are
governed by the Go module that exposes them, and the module is responsible for
their internal state.

Shared mutable state must live in a module, not in captured configuration.
Modules must not mutate captured language collections.

Arguments are passed by value for scalars and by reference for arrays, maps,
and native objects.

## Arrays and maps

Arrays are ordered collections:

```ptc
values = [1, 2, 3];
first = values[0];
values[0] = 10;
```

Maps are key/value collections:

```ptc
gateways = {"alpha": "10.0.0.1", "beta": "10.0.0.2"};
address = gateways["alpha"];
gateways["gamma"] = "10.0.0.3";
```

Maps are indexed with `[]`. Dot access is reserved for native objects and native
modules (see [Access](#access)).

Maps are open key/value collections: there is no fixed key set. Reading a
missing key evaluates to `null`.

Duplicate keys in a map literal are allowed; the last entry wins. Iteration
order over maps is unspecified and may vary between runs.

Out-of-range array access is an error, never `null`.

```ptc
if msg["Operator"] {
    ...
}

if msg["Operator"] != null {
    ...
}
```

`if msg["Operator"]` is a truthiness check: a present `""`, `0`, or `false` is
also falsey. Use `msg["Operator"] != null` to check presence.

### Collection state

During configuration, collections are mutable. When configuration ends, every
language collection reachable from captured environments is recursively
frozen. Freezing applies to the collection object, not to the variable name:
creating another reference to a frozen collection does not make it mutable.

Collections created inside a callback are mutable and belong to that
invocation. If a collection escapes the invocation through a custom `Callable`,
it remains mutable; a module must not mutate or retain it after the call unless
it explicitly takes ownership.

Native objects are not frozen recursively: the language does not traverse
their internal state. That state is the responsibility of the Go module that
exposes the object.

Mutability is implicit and has no syntax: freezing is automatic and transparent
to the script. A write to a frozen collection is an error.

## Imports and visibility

Particle distinguishes two different things:

- **source files** are `.ptc` files imported with `import`;
- **native modules** are libraries registered by the environment before
  compilation and obtained with `module("name")` (see
  [Native modules](#native-modules)).

This section covers source files.

`import "path" as ns;` executes the file once and exposes its public top-level
declarations through the `ns` namespace:

```ptc
import "./database/postgres.ptc" as postgres;

postgres.DeliveryDB.Query("SELECT 1");
```

Each `.ptc` file is a source file namespace. Import paths are resolved relative
to the importing file, must start with `./` or `../`, must end with `.ptc`, and
must not escape the filesystem root. Missing imports are compile-time errors.

Import statements must appear before other statements in a file.

Visibility follows Go: a top-level identifier starting with an uppercase letter
is public and can be reached read-only through the namespace; one starting with
a lowercase letter is private to its file.

```ptc
// database/postgres.ptc
log = module("log");                       // private
postgres = module("postgres");             // private
DeliveryDB, err = postgres.Connect(...);   // public
```

Callback parameters are local to their execution unit and are not exported. Map
keys and decoded JSON fields are not identifiers, so the visibility rule does
not apply to them.

An import alias is a namespace, not a first-class value. It can
only be used as `ns.Name`, is immutable and read-only, and cannot be assigned
to. Aliases are unique within a file and cannot be shadowed by a local name.
`Name` must be a public top-level declaration of the imported file; private and
unknown names are compile-time errors.

A source file is parsed together with the importing file. Its top-level code
becomes part of the script's execution units, and its public names become
available through the namespace.

Import cycles are a compile-time error.

## Access

Maps (including decoded JSON and database rows) are indexed with `[]`. Native
objects and native modules use `.`:

```ptc
row["gateway_name"];
msg["Operator"];
pdu.Body.SourceAddr;
smpp.ClientConnected;
```

This distinction is deliberate: `.` never reads a map key, even if the key looks
like an identifier. Source-file namespaces also use `.` (`postgres.DeliveryDB`),
but a namespace is resolved at compile time and is not a map value.

Indexing a map with a missing key evaluates to `null`. Out-of-range array access
is an error.

## Errors

Particle has no exceptions. Fallible module methods return an error as their last
value. If there is no other result, the error is the only return value:

```ptc
err = mysql.LegacyDB.Exec("DROP TABLE temp;");
if err {
    log.Error(err);
    return err;
}

rows, err = mysql.LegacyDB.Query("SELECT * FROM gateways");
if err {
    log.Error(err);
    return err;
}
```

`null` means "no error". A non-`null` error is truthy, so `if err` is the standard
check. `if !err` means success.

Errors may be ignored; there is no compiler warning for an unchecked error.
There is no `try`/`catch`.

Errors are native values and can be passed to `log.Error` and formatted like
other values.

## Diagnostics

Lexer, parser, validation, resolution, and runtime errors are reported as
`file:line:column: message`:

```text
config/main.ptc:12:9: undefined name "gateway"
config/main.ptc:14:7: cannot add int64 and string
```

Import chains include the importer position and the imported location:

```text
main.ptc:1:1: import "./postgres.ptc": postgres.ptc:4:12: module "postgres" is not registered
```

Callback errors use the position in the file where the callback was defined.
The original error chain is preserved, so `errors.Is` and `errors.AsType` still
find wrapped host errors.

## Execution model

A Particle script has two phases.

**Configuration phase.** The entry file and its imported source files are
parsed; their top-level execution units run. This builds module state:
connections, servers, clients, and registered callbacks. The phase ends when the
entry file finishes or a top-level `return` is executed. Captured collections are
frozen after successful configuration, including a successful early return.

Module methods called during configuration may initialize state, but they must
not dispatch callbacks or serve external events until configuration ends.

**Callback execution phase.** The script has no event loop of its own. Modules
run on their own and, when an event occurs, invoke a registered callback. A
callback is a runtime object containing compiled code and a captured environment (see [Callbacks](#callbacks)). The
module calls it through the evaluator, which
pushes a private frame and runs the callback body.

Each invocation gets its own frame: parameters, locals, and temporaries. The
compiled code and captured language collections are frozen and read-only;
native objects are not frozen recursively. The evaluator keeps no shared
mutable stack or global state. Callbacks can therefore be invoked concurrently
from multiple goroutines without a global evaluator lock.

Mutable runtime state belongs to modules. A module method that mutates state
must be safe for concurrent calls or synchronize internally. There is no
autonomous script loop; if periodic work is needed, a module must drive it by
invoking a callback.

The host can associate a context with configuration and callback invocations.
The evaluator checks cancellation between statements and loop iterations and
passes the context to context-aware module methods; cancellation errors are
reported with the statement position.

The language does not define a concurrency model or process lifetime; those are
decided by the Go host.

## Native modules

Particle has no standard modules: the only built-in module facility is the
`module` function. `module("name")` returns a module object registered by the
embedding environment.

Module lookup is strict:

- `module` is a built-in function; it must be called directly and cannot be
  shadowed;
- the argument must be a string literal;
- the name is matched exactly and is case-sensitive;
- if no module is registered under that name before compilation, the script
  does not compile.

```ptc
log = module("log");       // ok: registered by the host
x = module("unknown");     // compile error: not registered
```

The language does not define which names exist or what members they expose. The
following names are **not** part of Particle; they are the modules the e2e test
host registers for `testdata/e2e/main.ptc`:

| Native module | Members used in the e2e fixture                                                |
|---------------|--------------------------------------------------------------------------------|
| `log`         | `Error`, `Info`                                                                |
| `http`        | `Listen`, `GET`, `POST`, `BadRequest`, `InternalServerError`, `Accepted`       |
| `smpp`        | `Client`, `ClientConnected`, `ClientDisconnected`, `DeliverSM`, `SplitMessage` |
| `strings`     | `TrimSpace`, `Printf`                                                          |
| `json`        | `Decode`                                                                       |
| `mysql`       | `Connect`                                                                      |
| `postgres`    | `Connect`                                                                      |

Native objects expose methods and fields:

| Native object     | Members used in the e2e fixture           |
|-------------------|-------------------------------------------|
| HTTP server       | `On`                                      |
| HTTP request      | `Body`                                    |
| HTTP response     | `Status`, `Json`                          |
| HTTP GET response | `Body`                                    |
| SMPP client       | `OnEvent`, `OnPDU`, `Start`, `SubmitSM`   |
| SMPP PDU          | `Body.SourceAddr`, `Body.DestinationAddr` |
| SMPP source       | `GatewayName`                             |
| Database handle   | `Exec`, `Query`, `Ping`                   |

Formatting convention: formatting functions such as `log.Info` and
`strings.Printf` take a format string followed by an array of arguments. Some
log functions also accept a single value directly:

```ptc
log.Error(err);
log.Info("Gateway connected: %s", [msg]);
strings.Printf("message sent to %s", [operator["Name"]]);
```

This is a native-module convention, not a language-level variadic syntax.
More generally, a native method that needs variable arguments accepts a final
array or map and interprets it; Particle does not spread arguments implicitly.
Host modules that serialize values, such as `response.Json`, must handle `error`
values.

Module methods are host code. Particle does not recover panics: a panic in a
module method is a bug in the embedding application and is not converted into a
script error. Modules must validate the arguments they receive. With
`HostFunc`, a returned `error` normally becomes a Particle error value; a
non-nil error returned by `Callable.Call` aborts evaluation.

Host modules use `particle.Args` to check arity and argument types without
panicking. `Expect` and `AtLeast` validate the argument count; `String`, `Int`,
`Float`, `Bool`, `Array`, `Map`, `Callable`, `Object`, and `Value` return a
checked value or an error. `HostFunc` treats `Args` errors and errors created
with `ArgumentErrorf` as hard evaluation errors, so an invalid module call
aborts with a diagnostic instead of producing a value.

Module methods that need cancellation use `HostFuncContext` or implement
`ContextCallable`. `CallWithContext` is the recommended way for a module to
invoke a callback: it propagates the context to a `ContextCallable` and falls
back to `Callable.Call` otherwise.

Maps are Go maps exposed by modules. A lookup uses Go's comma-ok form: a missing
key becomes Particle `null`. A present key with a Go `nil` value also becomes
`null`.

## Grammar

EBNF:

```ebnf
script       = { statement } ;
statement    = importStmt
             | ifStmt
             | forStmt
             | returnStmt
             | breakStmt
             | continueStmt
             | assignment
             | incDecStmt
             | exprStmt ;

importStmt   = "import" string "as" ident ";" ;
ifStmt       = "if" expr block [ "else" ( ifStmt | block ) ] ;
forStmt      = "for" ident [ "," ident ] "in" expr block ;
returnStmt   = "return" [ expr ] ";" ;
breakStmt    = "break" ";" ;
continueStmt = "continue" ";" ;

assignment   = target { "," target } "=" expr ";"
             | target assignOp expr ";" ;
assignOp     = "+=" | "-=" | "*=" | "/=" | "%=" ;
incDecStmt   = target ( "++" | "--" ) ";" ;
target       = ident { "[" expr "]" | "." ident } ;
exprStmt     = expr ";" ;

block        = "{" { statement } "}" ;

expr         = logicalOr ;
logicalOr    = logicalAnd { "||" logicalAnd } ;
logicalAnd   = equality { "&&" equality } ;
equality     = relational { ( "==" | "!=" ) relational } ;
relational   = addition { ( "<" | "<=" | ">" | ">=" ) addition } ;
addition     = multiplication { ( "+" | "-" ) multiplication } ;
multiplication = unary { ( "*" | "/" | "%" ) unary } ;
unary        = ( "!" | "-" ) unary | postfix ;
postfix      = primary { "(" [ expr { "," expr } [ "," ] ] ")"
                       | "[" expr "]"
                       | "." ident } ;
primary      = "null" | "true" | "false" | number | string
             | ident
             | "(" expr ")"
             | array
             | map
             | func ;

array        = "[" [ expr { "," expr } [ "," ] ] "]" ;
map          = "{" [ mapEntry { "," mapEntry } [ "," ] ] "}" ;
mapEntry     = expr ":" expr ;
func         = "func" "(" [ ident { "," ident } ] ")" block ;

ident        = letter { letter | digit | "_" } ;
```

String literals: `"..."` supports `\\`, `\"`, `\n`, `\r`, and `\t`; `` `...` ``
is raw and may span lines. There is no interpolation.

`else if` is parsed as `else` followed by an `if` statement.

## Open questions

None at the moment.

## Development

Contribution guidelines and local checks are in
[CONTRIBUTING.md](CONTRIBUTING.md); `make help` lists the local service
commands. Release history is in [CHANGELOG.md](CHANGELOG.md), compatibility and
supported Go versions are in [COMPATIBILITY.md](COMPATIBILITY.md), and security
reports should follow [SECURITY.md](SECURITY.md).
