# Compatibility Policy

Particle follows [Semantic Versioning](https://semver.org/) for the public
contract described below. Starting with `v1.0.0` these rules apply. Earlier
`0.x` minor releases could contain breaking changes; patch releases were
reserved for fixes and documentation.

## Covered by semver

### Go API

The exported identifiers of the root `particle` package are the supported
embedding API. This includes their documented behavior:

- `Compiler`, `Program`, and the compile/configure lifecycle;
- `Closure`, `Module`, `Object`, `MutableObject`, `Callable`,
  `ContextCallable`, `HostFunc`, and `HostFuncContext`;
- `Args`, `ArgumentErrorf`, and `CallWithContext`;
- `Value`, `Array`, `Map`, `NewArray`, `NewMap`, and `Freeze`;
- the Go value bridge, including which Go values become Particle values and
  which arrays and maps are copied;
- the freeze and concurrency guarantees for callbacks and captured collections;
- the module boundary contract: error values versus hard errors, panic policy,
  and context propagation.

Adding a method to an existing exported interface is a major change. Adding a
new optional interface or a new exported identifier is normally a minor change.

### Particle language

The documented syntax and semantics of `.ptc` files are part of the contract:

- accepted syntax, keywords, operators, and statement forms;
- values, truthiness, equality, arithmetic, and evaluation order;
- assignment, control flow, imports, visibility, and module lookup;
- callback creation, capture, invocation, freeze, and return semantics;
- error propagation and the presence of source positions in diagnostics.

New syntax, keywords, built-ins, or value semantics that change how existing
valid programs parse or behave are major changes. Purely additive syntax that
cannot affect existing valid programs is a minor change.

### Diagnostics

It is covered that a failure is reported as an error, that diagnostics carry a
source position when one is available, and that wrapped host errors remain
discoverable through `errors.Is` and `errors.AsType`. The exact wording and
formatting of error messages are informative and may change in a minor or patch
release.

## Not covered by semver

- the exact text of error messages;
- `example/`, `testdata/`, and benchmark code;
- unexported identifiers and internal implementation details;
- performance characteristics, allocation counts, and generated code shape;
- map iteration order, which is explicitly unspecified;
- goroutine scheduling and host process lifetime;
- native modules supplied by the embedding host and their APIs;
- behavior of Go versions outside the supported range below.

## Supported Go versions

- The minimum supported Go version is the version declared by the `go`
  directive in [`go.mod`](go.mod): currently **Go 1.27**.
- Particle supports Go 1.27 and newer. CI tests the minimum (`1.27.x`) and the
  current `stable` release.
- Use the latest patch release of a supported Go minor version. Older patch
  releases are not tested separately.
- Raising the minimum supported Go version is a minor release. It must be noted
  in [`CHANGELOG.md`](CHANGELOG.md) and must not silently change the language or
  Go API contract.
