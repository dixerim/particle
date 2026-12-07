# Contributing

Thanks for contributing to Particle.

## Requirements

- Go 1.27 or newer (see [`go.mod`](go.mod) and
  [`COMPATIBILITY.md`](COMPATIBILITY.md)).
- [golangci-lint](https://golangci-lint.run/) v2 for the lint check. CI uses
  `v2.15.0`; the same version can be installed locally with:

  ```sh
  go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
  ```

## Getting started

```sh
git clone https://github.com/dixerim/particle.git
cd particle
go mod download
go test ./...
```

## Before submitting

Run the same checks as CI:

```sh
gofmt -l .
go vet ./...
golangci-lint run ./...
go test ./...
go test -race ./...
go test -run=^$ -bench=. -benchtime=1x .
```

Short fuzz runs are also useful when touching the lexer, parser, evaluator, or
module boundary:

```sh
go test -run=^$ -fuzz=FuzzCompile -fuzztime=10s .
go test -run=^$ -fuzz=FuzzConfigure -fuzztime=10s .
```

`gofmt -l .` must print nothing.

The same checks are available through Make:

```sh
make help   # list all service targets
make check  # formatting, vet, lint, tests
make ci     # formatting, vet, lint, race tests, benchmark smoke
```

`make fuzz`, `make bench`, `make cover`, `make run-http`, and
`make run-hotreload` are also available.

## Tests

- Add a regression test for every bug fix and new behavior.
- Prefer table-driven tests where the same behavior is checked against several
  inputs.
- Keep tests deterministic. Map iteration order is unspecified, so tests must
  not depend on it.
- Avoid new dependencies unless they are clearly necessary.

## Code changes

- Follow the style of the surrounding code and keep changes focused.
- Document exported identifiers.
- Error messages start with a lowercase letter.
- Do not recover panics from host modules: module panics are application bugs.
- Changes to the language must update the relevant README sections, the grammar
  in the README when applicable, `testdata/syntax.ptc` when appropriate, and
  `CHANGELOG.md`.
- Changes to the public Go API must update their doc comments, the examples when
  relevant, and `CHANGELOG.md`.

## Commits and pull requests

- Use an imperative, descriptive commit subject.
- Keep unrelated changes out of the same commit when practical.
- In a pull request, explain the behavior change, the reason for it, and what
  was tested.

## Reporting bugs

Open a GitHub issue with:

- the Go version and Particle commit or version;
- a minimal `.ptc` reproduction, if applicable;
- the expected and actual behavior.

Security-sensitive reports should follow [`SECURITY.md`](SECURITY.md) instead.

## License

By contributing, you agree that your contribution is licensed under the Apache
License 2.0, the same license as this project. See [`LICENSE`](LICENSE).
