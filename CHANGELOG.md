# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.1] - 2026-12-07

### Changed

- README: centered logo, tagline, Go Reference badge, and `go get` install
  instructions.

## [1.0.0] - 2026-12-07

This is the first stable release. The module path is now
`github.com/dixerim/particle`; update imports accordingly.

### Added

- Arithmetic (`-`, `*`, `/`, `%`), numeric comparisons (`<`, `<=`, `>`, `>=`),
  compound assignment (`+=`, `-=`, `*=`, `/=`, `%=`), and postfix `++`/`--`.
- Source positions on AST nodes and `file:line:column` diagnostics for compile
  and runtime errors, including imports and callbacks.
- Module argument binding helpers: `Args`, `ArgumentErrorf`.
- Context propagation: `ContextCallable`, `HostFuncContext`,
  `Program.ConfigureContext`, `Closure.CallContext`, and `CallWithContext`.
- Expanded package documentation in `doc.go`, including embedding, values,
  modules, callbacks, diagnostics, and compatibility.
- `Makefile` with local build, lint, test, fuzz, benchmark, and example targets.
- Compatibility and supported Go version policy in `COMPATIBILITY.md`.
- CI workflow with `golangci-lint`, fuzz targets, and benchmarks.

### Changed

- Reduced callback and `HostFunc` allocations; added performance benchmarks.
- `Program.Configure` is single-use; repeated configuration returns an error.
- `NewArray` and `NewMap` copy their input.
- Assignment evaluates target locations before the right-hand side.
- Comparing a non-comparable native object is an evaluation error.
- Module path is now `github.com/dixerim/particle`.
- The `go` directive is `1.27`.

### Fixed

- Module argument errors abort evaluation with a diagnostic instead of
  producing a value or indexing unchecked arguments.
- Language error messages consistently start with a lowercase letter.

## [0.3.0] - 2026-12-05

### Added

- `Compiler.Compile` accepts the filesystem and entry point at compile time.
- Hot-reload HTTP example with atomically replaceable routes.

### Changed

- A `Compiler` is created without filesystem or entry point arguments and can
  be reused for sequential compilations.

## [0.2.0] - 2026-12-04

### Added

- `return [expr];` statements with error propagation to the Go host.
- `errors.Is` and `errors.AsType` support for returned errors.

### Changed

- `exit()` was removed in favor of `return` and `return err`.
- Freeze runs only after successful configuration.
- A return in an imported file aborts configuration; a return in a callback ends
  only that invocation.

## [0.1.0] - 2026-12-04

### Added

- Initial stable implementation: compiler, parser, evaluator, callbacks,
  collection freezing, concurrent callback execution, e2e fixture, and
  runnable examples.

[1.0.1]: https://github.com/dixerim/particle/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/dixerim/particle/compare/v0.3.0...v1.0.0
[0.3.0]: https://github.com/dixerim/particle/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/dixerim/particle/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/dixerim/particle/releases/tag/v0.1.0
