# Brennan Toolkit. `make help` lists the targets.
GO       ?= go
PKG      := github.com/moon127/brennan-toolkit
# The version comes from the latest vX.Y.Z tag; untagged builds use the default in
# internal/version. Override with `make BRENNAN_VERSION=1.2.3` (not $VERSION, which shells often set).
BRENNAN_VERSION ?= $(patsubst v%,%,$(shell git describe --tags --match 'v[0-9]*' --dirty 2>/dev/null))
COMMIT   := $(shell git rev-parse HEAD 2>/dev/null)
LDFLAGS  := -s -w -X $(PKG)/internal/version.Commit=$(COMMIT)
ifneq ($(BRENNAN_VERSION),)
LDFLAGS  += -X $(PKG)/internal/version.Version=$(BRENNAN_VERSION)
endif
EXE      := $(shell $(GO) env GOEXE)
GOOS     := $(shell $(GO) env GOOS)
# Windows ships two programs from the same code (D20): brennan.exe, the command
# line (a console program), and "Brennan Toolkit.exe", the app (a GUI program, so
# a double-click opens no console window, and it always opens the app).
APP_LDFLAGS := $(LDFLAGS) -H windowsgui -X $(PKG)/internal/cli.AppOnly=true
COVERAGE_MIN ?= 90

.PHONY: help build run test cover lint fmt check hooks clean

help:            ## list targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-8s %s\n", $$1, $$2}'

build:           ## build bin/brennan (and on Windows, bin/Brennan Toolkit.exe)
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/brennan$(EXE) ./cmd/brennan
ifeq ($(GOOS),windows)
	$(GO) build -trimpath -ldflags "$(APP_LDFLAGS)" -o "bin/Brennan Toolkit.exe" ./cmd/brennan
endif

run: build       ## build and open the app
ifeq ($(GOOS),windows)
	"./bin/Brennan Toolkit.exe"
else
	./bin/brennan$(EXE)
endif

test:            ## Go tests (race detector), the coverage gate, then the script tests
	$(GO) test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	@scripts/coverage-gate.sh coverage.out $(COVERAGE_MIN)
	@scripts/test-scripts.sh

cover: test      ## write and open the HTML coverage report
	$(GO) tool cover -html=coverage.gate.out -o coverage.html
	@open coverage.html 2>/dev/null || xdg-open coverage.html

lint:            ## gofmt check, go vet, golangci-lint
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	golangci-lint run

fmt:             ## format the code
	golangci-lint fmt

check: lint test ## everything CI runs

hooks:           ## install the git pre-commit and commit-msg hooks
	ln -sf ../../scripts/pre-commit .git/hooks/pre-commit
	ln -sf ../../scripts/commit-msg .git/hooks/commit-msg

clean:           ## remove build and coverage output
	rm -rf bin dist coverage.out coverage.gate.out coverage.html
