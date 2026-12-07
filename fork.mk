# Fork checks. Scope follows the fork diff so upstream's existing lint debt stays out of the gate.
GOLANGCI_LINT_VERSION ?= v2.15.0
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
FORK_BASE = $(eval FORK_BASE := $(shell .github/scripts/fork-base.sh))$(FORK_BASE)
FORK_PKGS = $(eval FORK_PKGS := $(shell .github/scripts/fork-packages.sh $(FORK_BASE) -tags with_gvisor))$(FORK_PKGS)
FORK_TEST_ENV := CGO_ENABLED=0 SKIP_INTEROP_TEST=1

.PHONY: check fork-lint fork-test fork-cross test test-race

check: fork-lint fork-test fork-cross

fork-lint:
	$(GOLANGCI_LINT) run --new-from-rev=$(FORK_BASE) ./...

# Upstream CI drops listener/inbound tests on macOS because its interop tests hang
# there; keep running the fork's own tests in that package.
INBOUND_PKG := github.com/metacubex/mihomo/listener/inbound
ifeq ($(shell uname -s),Darwin)
FORK_TEST_PKGS = $(filter-out $(INBOUND_PKG),$(FORK_PKGS))
FORK_INBOUND_RUN = '^($(shell sed -n 's/^func \(Test[A-Za-z0-9_]*\).*/\1/p' listener/inbound/fork_*_test.go | paste -sd'|' -))$$'
else
FORK_TEST_PKGS = $(FORK_PKGS)
endif

fork-test:
	$(FORK_TEST_ENV) go test -count=1 -tags with_gvisor ./internal/forkcheck $(FORK_TEST_PKGS)
ifeq ($(shell uname -s),Darwin)
	$(if $(filter $(INBOUND_PKG),$(FORK_PKGS)),$(FORK_TEST_ENV) go test -count=1 -tags with_gvisor -run $(FORK_INBOUND_RUN) $(INBOUND_PKG))
endif

# Android embedding builds with cmfa; the other targets are the release platforms.
fork-cross:
	@set -e; for target in linux/amd64 windows/amd64 darwin/arm64; do \
		echo "go vet $$target"; \
		GOOS=$${target%/*} GOARCH=$${target#*/} CGO_ENABLED=0 go vet -tags with_gvisor ./internal/forkcheck $(FORK_PKGS); \
	done
	GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet -tags with_gvisor,cmfa ./internal/forkcheck $(FORK_PKGS)

test:
	$(FORK_TEST_ENV) go test -count=1 ./...
	$(FORK_TEST_ENV) go test -count=1 -tags with_gvisor ./...

test-race:
	CGO_ENABLED=1 go test -race -count=1 -tags with_gvisor $(FORK_PKGS)
