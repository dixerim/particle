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
    - [x] `exit()` only outside `func`
    - [x] `exit()` takes no arguments and must be called directly
    - [x] `exit` cannot be shadowed
    - [x] `return` only inside `func`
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
- [ ] Import/path edge cases:
    - [ ] missing file diagnostics
    - [ ] invalid/escaping paths
    - [ ] `.ptc` extension and relative-path rules

## Runtime contract

- [ ] Value model:
    - [ ] `null`
    - [ ] `bool`
    - [ ] `number`
    - [ ] `string`
    - [ ] `array`
    - [ ] `map`
    - [ ] `callback`
    - [ ] `error`
    - [ ] host object
- [ ] One array type and one map type
- [ ] Mutable/frozen collection state
- [ ] `Module` interface (beyond `Name()`)
- [ ] `Callable` interface for callbacks
- [ ] Module member lookup
- [ ] Go value bridge
- [ ] Error-as-last-value mapping

## Configuration evaluator

- [ ] Execute top-level execution units
- [ ] Assignment:
    - [ ] identifier
    - [ ] index
    - [ ] field
    - [ ] multiple assignment
- [ ] `if` / `else if` / `else`
- [ ] `for value in`
- [ ] `for key, value in`
- [ ] `break` / `continue`
- [ ] Module method calls
- [ ] `exit()`
- [ ] Configuration-phase errors

## Callbacks and freeze

- [ ] Free-variable analysis
- [ ] Closure object: code + captured environment
- [ ] Callback invocation frame
- [ ] Go adapter / `Callable`
- [ ] Invocation-local assignment and definite assignment
- [ ] Recursive freeze of captured language collections
- [ ] Write to frozen collection is an error
- [ ] Native objects are not frozen recursively

## Concurrency and end-to-end

- [ ] Immutable `Program`/AST
- [ ] Per-call frames with no shared evaluator state
- [ ] Module thread-safety contract
- [ ] Concurrent callback stress test
- [ ] End-to-end test: config + test host module
- [ ] Run `example/main.ptc` against test host modules
