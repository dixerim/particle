# Security Policy

## Supported versions

Particle is currently pre-1.0. Security fixes are applied to the latest release
and to `main`; older releases are not maintained unless explicitly stated.

## Reporting a vulnerability

Please do not open a public issue for a security problem.

Use GitHub's private vulnerability reporting for this repository:

https://github.com/dixerim/particle/security/advisories/new

If private reporting is unavailable, contact the repository owner through
GitHub without disclosing the details publicly.

Please include:

- the affected version, tag, or commit;
- the Go version and platform;
- a minimal reproduction or proof of concept;
- the impact you expect and any suggested fix.

Reports are handled on a best-effort basis. We will try to confirm the issue,
prepare a fix, and coordinate disclosure with the reporter.

## Scope and threat model

Particle is an embedded configuration language. Scripts are executed by a Go
host with access to every module the host registers; the language does not
sandbox module code.

In scope:

- the lexer, parser, compiler, validator, and evaluator;
- runtime diagnostics and source positions;
- collection freezing and read-only guarantees;
- the Go value bridge and module boundary;
- concurrency guarantees for callbacks and programs.

Out of scope:

- bugs or vulnerabilities in host modules and the capabilities they expose;
- a host that registers unsafe modules or exposes sensitive data to scripts;
- abuse of host functionality that is intentionally available to scripts;
- the example programs under `example/`, which are demonstrations.

Hosts are responsible for deciding which modules and capabilities are
available to a script.
