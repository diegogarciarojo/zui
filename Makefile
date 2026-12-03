# Canonical task runner. Mirrors .github/workflows/ci.yml so `make verify`
# reproduces the PR gate locally. Run `make help` for the list.

SHELL := bash
FRONTEND = frontend

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

# go:embed of internal/web/dist needs the dir to exist even when the
# frontend bundle has not been built. CI stubs it the same way.
.PHONY: dist-stub
dist-stub:
	@mkdir -p internal/web/dist && touch internal/web/dist/.gitkeep

.PHONY: vet
vet: dist-stub ## go vet
	go vet ./...

.PHONY: lint-fe
lint-fe: ## oxlint on frontend sources
	cd $(FRONTEND) && npm run lint

.PHONY: lint-sh
lint-sh: ## ShellCheck (errors only) on the install/update/CLI scripts
	shellcheck --severity=error install.sh update.sh z-ui.sh tools/set-repo.sh

.PHONY: lint
lint: vet lint-fe ## Go vet + frontend linter

.PHONY: typecheck
typecheck: ## tsc --noEmit
	cd $(FRONTEND) && npm run typecheck

.PHONY: test-go
test-go: dist-stub ## Go tests (shuffle, no cache)
	go test -shuffle=on -count=1 ./...

.PHONY: race
race: dist-stub ## Go tests with the race detector (needs a C compiler)
	go test -race -shuffle=on -count=1 -timeout 25m ./...

.PHONY: test-fe
test-fe: ## Frontend tests (vitest)
	cd $(FRONTEND) && npm test

.PHONY: test
test: test-go test-fe ## All tests

.PHONY: build-fe
build-fe: ## Build the Vite bundles into internal/web/dist
	cd $(FRONTEND) && npm run build

.PHONY: build
build: build-fe ## Build the frontend then the Go binary (./z-ui)
	go build -o z-ui$(shell go env GOEXE) .

.PHONY: verify
verify: lint typecheck test build ## Full local gate (mirrors CI)
	@echo "verify: OK"
