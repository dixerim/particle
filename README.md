# Particle

Particle is the configuration language for FreeMAS, a programmable SMS message
processing server. A Particle script configures native modules, wires them
together, and registers event handlers. The language itself defines no standard
modules; modules are provided by the embedding environment.

Particle is not a general-purpose programming language and has no runtime of its
own: a script is parsed into execution units that the Go host runs. Concurrency,
process lifetime, and scheduling are host concerns, not language concerns.

> **Status:** experimental. This document is the language reference and a design
> draft. Items marked _Provisional_ are current working choices that may still
> change.

See [`example/main.ptc`](example/main.ptc) for a complete configuration script.

## Contents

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
- [Execution model](#execution-model)
- [Native modules](#native-modules)
- [Grammar](#grammar)
- [Open questions](#open-questions)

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
`func`, `true`, `false`, and `nil`. `module` and `exit` are built-in functions,
not keywords. `module` is restricted: it must be called directly with a string
literal and cannot be shadowed.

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
    exit();
}
```

A `func` literal is an expression, not a statement, so a simple statement that
contains one still ends with `;`:

```ptc
handler = func(request, response) {
    response.Json({"ok": true});
};
```

## Values

| Type          | Examples                            | Notes                                      |
|---------------|-------------------------------------|--------------------------------------------|
| `nil`         | `nil`                               | absence of a value; falsey                 |
| `bool`        | `true`, `false`                     |                                            |
| number        | `0`, `42`, `3.14`                   | _Provisional:_ decimal integers and floats |
| string        | `"hello"`                           | UTF-8; escaped or raw                      |
| array         | `[1, 2, 3]`                         | ordered, mutable                           |
| map           | `{"a": 1, "b": 2}`                  | key/value, mutable                         |
| callback      | `func(x) { ... }`                   | passed to native modules                   |
| error         | returned by fallible module methods | truthy when non-`nil`                      |
| native object | `mysql.LegacyDB`, `httpServer`      | returned by native modules                 |

_Provisional:_ arrays, maps, and native objects use reference semantics.
Assigning an array or map copies the reference, not the contents. Scalars are
immutable.

Data-model details such as numeric width, map key equality, iteration order, and
error representation come from the Go values exposed by modules. Particle does
not redefine them.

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
| `nil`                    | `false`            |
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
| Non-nil error            | `true`             |
| Non-nil native object    | `true`             |
| Callback                 | `true`             |

These rules apply consistently to conditional statements and logical operators (`!`, `&&`, `||`).

```ptc
if err {
    log.Error(err);
    return;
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
have the same boolean evaluation. For example, `0`, `""`, `[]`, and `nil` all
evaluate to `false`, but are not equal to each other.

## Operators

The operator set is intentionally small:

| Precedence  | Operators       | Notes                                    |
|-------------|-----------------|------------------------------------------|
| 1 (highest) | `()`, `[]`, `.` | call, index, field/method                |
| 2           | `!`             | logical not                              |
| 3           | `+`             | numeric addition or string concatenation |
| 4           | `==`, `!=`      | strict; different types are not equal    |
| 5           | `&&`            | short-circuit                            |
| 6 (lowest)  | `\|\|`          | short-circuit                            |

Parentheses group expressions. `+` requires both operands to be numbers or both
to be strings; mixed types are an error.

Assignment is a statement, not an expression, so `a = b = c;` is not valid.
Compound assignment (`+=`, `-=`, ...), `++`/`--`, arithmetic other than `+`, and
ordering comparisons (`<`, `<=`, `>`, `>=`) are not defined.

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
assignment targets. Only `=` is supported; compound assignment is not defined.

`map[key] = value` inserts a new key or updates an existing one. `array[i] =
value` requires an existing index; out-of-range assignment is an error.

A source file is a namespace. Within the current file, `x = ...` creates `x` if
it does not exist, or assigns to it if it does. Every name in the current file is
writable from that file.

Names from another source file follow the visibility rules: private (lowercase)
names are not visible at all, and public (uppercase) names are visible through
the namespace but read-only. There is no separate scope model beyond this.

```ptc
import "./database/postgres.ptc" as postgres;

rows, err = postgres.DeliveryDB.Query("..."); // read: ok
postgres.DeliveryDB = ...;                    // error: imported names are read-only
```

## Control flow

### if

```ptc
if err {
    log.Error(err);
    exit();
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

`return;` exits the current callback early.

### exit

`exit();` aborts configuration. It takes no arguments and exists only during
the configuration phase: it is not available at runtime and is only valid
outside `func` bodies. Inside a callback, use `return;` to stop that callback.
The host decides how to report the aborted configuration.

```ptc
err = mysql.LegacyDB.Exec("...");
if err {
    log.Error(err);
    exit();              // configuration phase: ok
}

httpServer.On(http.POST, func(request, response) {
    // exit();           // compile error: callbacks run at runtime
    return;
});
```

## Callbacks

Functions are used as callbacks passed to native modules:

```ptc
httpServer.On(http.POST, func(request, response) {
    log.Info("request: %s", [request["path"]]);
    response.Json({"ok": true});
});
```

A callback receives its parameters from the module and can read the file's
configuration and module handles. It is an execution unit, not a separate scope
model.

_Provisional:_ arguments are passed by value for scalars and by reference for
arrays, maps, and native objects.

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

Reading a missing map key or an out-of-range array index is an error, never
`nil`. When the container shape is statically known (literals and configuration
values), the compiler rejects the access. For dynamic values produced by modules (database rows, decoded JSON), the
error is raised when the execution unit
runs.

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
to the importing file.

_Provisional:_ import statements must appear before other statements in a file.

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

_Provisional:_ an import alias is a namespace, not a first-class value. It can
only be used as `ns.Name`, is immutable and read-only, and cannot be assigned
to.

A source file is parsed together with the importing file. Its top-level code
becomes part of the script's execution units, and its public names become
available through the namespace.

_Provisional:_ import cycles are a compile-time error.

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

Indexing a map with a key that is not present, or an array with an out-of-range
index, is an error: compile-time when the shape is known, execution-time
otherwise. It never evaluates to `nil`.

## Errors

Particle has no exceptions. Fallible module methods return an error as their last
value. If there is no other result, the error is the only return value:

```ptc
err = mysql.LegacyDB.Exec("DROP TABLE temp;");
if err {
    log.Error(err);
    exit();
}

rows, err = mysql.LegacyDB.Query("SELECT * FROM gateways");
if err {
    log.Error(err);
    exit();
}
```

`nil` means "no error". A non-`nil` error is truthy, so `if err` is the standard
check. `if !err` means success.

Errors may be ignored; there is no compiler warning for an unchecked error.
There is no `try`/`catch`.

_Provisional:_ errors are native values and can be passed to `log.Error` and
formatted like other values.

## Execution model

A Particle script is parsed into execution units. The language does not define a
runtime, a concurrency model, or a process lifetime; those are decided by the Go
host that executes the units. Concurrency is therefore not a language question.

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
log = module("log");       // ok: registered by FreeMAS
x = module("unknown");     // compile error: not registered
```

The language does not define which names exist or what members they expose. The
following names are **not** part of Particle; they are the modules registered by
FreeMAS and used by `example/main.ptc`:

| Native module | Members used in the example                                                    |
|---------------|--------------------------------------------------------------------------------|
| `log`         | `Error`, `Info`                                                                |
| `http`        | `Listen`, `GET`, `POST`, `BadRequest`, `InternalServerError`, `Accepted`       |
| `smpp`        | `Client`, `ClientConnected`, `ClientDisconnected`, `DeliverSM`, `SplitMessage` |
| `strings`     | `TrimSpace`, `Printf`                                                          |
| `json`        | `Decode`                                                                       |
| `mysql`       | `Connect`                                                                      |
| `postgres`    | `Connect`                                                                      |

Native objects expose methods and fields:

| Native object     | Members used in the example               |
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

## Grammar

_Provisional_ EBNF:

```ebnf
script       = { statement } ;
statement    = importStmt
             | ifStmt
             | forStmt
             | returnStmt
             | breakStmt
             | continueStmt
             | assignment
             | exprStmt ;

importStmt   = "import" string "as" ident ";" ;
ifStmt       = "if" expr block [ "else" ( ifStmt | block ) ] ;
forStmt      = "for" ident [ "," ident ] "in" expr block ;
returnStmt   = "return" ";" ;
breakStmt    = "break" ";" ;
continueStmt = "continue" ";" ;

assignment   = target { "," target } "=" expr ";" ;
target       = ident { "[" expr "]" | "." ident } ;
exprStmt     = expr ";" ;

block        = "{" { statement } "}" ;

expr         = logicalOr ;
logicalOr    = logicalAnd { "||" logicalAnd } ;
logicalAnd   = equality { "&&" equality } ;
equality     = addition { ( "==" | "!=" ) addition } ;
addition     = unary { "+" unary } ;
unary        = "!" unary | postfix ;
postfix      = primary { "(" [ expr { "," expr } [ "," ] ] ")"
                       | "[" expr "]"
                       | "." ident } ;
primary      = "nil" | "true" | "false" | number | string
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

None at the moment. Items marked _Provisional_ are working choices that may
still change.
