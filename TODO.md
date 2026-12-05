# Particle TODO

## Compiler

- [x] Compiler object: `fs.FS` + entry point
- [x] Module registration by name
- [x] Strict module lookup:
    - [x] string literal only
    - [x] direct call only
    - [x] must be registered
    - [x] cannot be shadowed
- [x] Statement parser
- [x] Import parser and resolution relative to the importing file
- [x] Import cycle detection
- [x] Flat expression AST
- [x] Pratt parser for expressions
- [x] Syntax coverage fixture (`testdata/syntax.ptc`)
- [x] Negative tests for module calls and unsupported syntax

- [x] Control-flow validation:
    - [x] `return` in configuration and callbacks
    - [x] `break` only inside `for`
    - [x] `continue` only inside `for`
- [x] Visibility and import namespaces:
    - [x] collect top-level declarations per file
    - [x] public/private by identifier case
    - [x] imported public names are read-only
    - [x] private names of another file are inaccessible
    - [x] duplicate import aliases are rejected
    - [x] import aliases cannot be shadowed
- [x] Undefined names and local scopes:
    - [x] resolve callback parameters/locals
    - [x] reject undefined identifiers
    - [x] definite assignment for callback locals
- [x] Import/path edge cases:
    - [x] missing file diagnostics
    - [x] invalid/escaping paths
    - [x] `.ptc` extension and relative-path rules

## Runtime contract

- [x] Value model:
    - [x] `null`
    - [x] `bool`
    - [x] `number`
    - [x] `string`
    - [x] `array`
    - [x] `map`
    - [x] `callback`
    - [x] `error`
    - [x] host object
- [x] One array type and one map type
- [x] Mutable/frozen collection state
- [x] `Module` interface (beyond `Name()`)
- [x] `Callable` interface for callbacks
- [x] Module member lookup
- [x] Go value bridge
- [x] Error-as-last-value mapping

## Configuration evaluator

- [x] Execute top-level execution units
- [x] Assignment:
    - [x] identifier
    - [x] index
    - [x] field
    - [x] multiple assignment
- [x] `if` / `else if` / `else`
- [x] `for value in`
- [x] `for key, value in`
- [x] `break` / `continue`
- [x] Module method calls
- [x] `return`
- [x] Configuration-phase errors

## Callbacks and freeze

- [x] Free-variable analysis
- [x] Closure object: code + captured environment
- [x] Callback invocation frame
- [x] Go adapter / `Callable`
- [x] Invocation-local assignment and definite assignment
- [x] Recursive freeze of captured language collections
- [x] Write to frozen collection is an error
- [x] Native objects are not frozen recursively

## Concurrency and end-to-end

- [x] Immutable `Program`/AST
- [x] Per-call frames with no shared evaluator state
- [x] Module thread-safety contract
- [x] Concurrent callback stress test
- [x] End-to-end test: config + test host module
- [x] Run `testdata/e2e/main.ptc` against test host modules

## Return semantics and error propagation (replaces `exit()`)

- [x] parser/AST: `return [expr];`, `stmt.Return *returnStmt`
- [x] validation/scope/resolver: allow top-level return, check operand, keep break/continue loop-only
- [x] runtime: `returnSignal`; null succeeds, error propagates, invalid/multi-value fails
- [x] imports/callbacks: imported return aborts config; callback return is per invocation
- [x] freeze only after successful config
- [x] remove `exit()` and all special handling/docs/tests
- [x] tests: config, callback, import, `errors.Is`/`errors.AsType`, freeze/no-freeze

## Compiler: `fs.FS` and entry point at `Compile` time (replaces `NewCompiler(fSys, entry)`)

- [x] `NewCompiler()` takes no arguments
- [x] `Compile(fSys, entry)` takes filesystem and entry point
- [x] imports resolve against the `fs.FS` passed to `Compile`
- [x] one `Compiler` can compile sequentially; concurrent `Compile` is not supported
- [x] returned `Program` owns its file map
- [x] update compiler tests
- [x] add sequential-compile test with different `fs.FS`/entry
- [x] update `example/http`
- [x] update `example/hotreload`
- [x] update README compiler snippets
