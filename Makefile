GO ?= go
GOFMT ?= gofmt
GOLANGCI_LINT ?= golangci-lint
FUZZTIME ?= 10s
BENCHTIME ?= 1s
COVER_PROFILE ?= coverage.out

.DEFAULT_GOAL := help

.PHONY: help build fmt fmt-check vet lint test test-race cover fuzz fuzz-compile fuzz-configure bench bench-smoke tidy check ci clean run-http run-hotreload

help: ## Show available targets
	@awk 'BEGIN { FS = ":.*## "; printf "Usage: make <target>\n\n" } /^[a-zA-Z0-9_-]+:.*## / { printf "  %-18s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Build all packages, including examples
	$(GO) build ./...

fmt: ## Format all Go sources
	$(GOFMT) -w .

fmt-check: ## Fail when any Go source needs formatting
	@test -z "$$($(GOFMT) -l .)" || { echo "gofmt required for:"; $(GOFMT) -l .; exit 1; }

vet: ## Run go vet
	$(GO) vet ./...

lint: ## Run golangci-lint
	@command -v $(GOLANGCI_LINT) >/dev/null 2>&1 || { echo "$(GOLANGCI_LINT) is required; see CONTRIBUTING.md"; exit 1; }
	$(GOLANGCI_LINT) run ./...

test: ## Run tests
	$(GO) test ./...

test-race: ## Run tests with the race detector
	$(GO) test -race ./...

cover: ## Run tests with a coverage profile
	$(GO) test ./... -coverprofile=$(COVER_PROFILE)
	$(GO) tool cover -func=$(COVER_PROFILE) | tail -1

fuzz: fuzz-compile fuzz-configure ## Run both fuzz targets briefly

fuzz-compile: ## Fuzz the compiler
	$(GO) test -run=^$$ -fuzz=FuzzCompile -fuzztime=$(FUZZTIME) .

fuzz-configure: ## Fuzz the evaluator
	$(GO) test -run=^$$ -fuzz=FuzzConfigure -fuzztime=$(FUZZTIME) .

bench: ## Run all benchmarks
	$(GO) test -run=^$$ -bench=. -benchmem -benchtime=$(BENCHTIME) .

bench-smoke: ## Run each benchmark once
	$(GO) test -run=^$$ -bench=. -benchtime=1x .

tidy: ## Tidy go.mod and go.sum
	$(GO) mod tidy

check: fmt-check vet lint test ## Fast local checks

ci: fmt-check vet lint test-race bench-smoke ## The same checks as CI

clean: ## Remove generated coverage output
	rm -f $(COVER_PROFILE)

run-http: ## Run the HTTP example
	$(GO) run ./example/http

run-hotreload: ## Run the hot-reload example
	$(GO) run ./example/hotreload
