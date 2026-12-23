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
GOARCH   := $(shell $(GO) env GOARCH)
# ffmpeg/build.sh's name for this machine: macos-universal, linux-x64, ...
FFMPEG_TARGET := $(if $(filter darwin,$(GOOS)),macos-universal,$(GOOS)-$(subst amd64,x64,$(GOARCH)))
# Windows ships two programs from the same code (D20): brennan.exe, the command
# line (a console program), and "Brennan Toolkit.exe", the app (a GUI program, so
# a double-click opens no console window, and it always opens the app).
APP_LDFLAGS := $(LDFLAGS) -H windowsgui -X $(PKG)/internal/cli.AppOnly=true
COVERAGE_MIN ?= 90
DEFAULT_VERSION := $(shell sed -n 's/^var Version = "\(.*\)"/\1/p' internal/version/version.go)

.PHONY: help build run test cover icons screenshots lint fmt check hooks clean licenses dist shell-scripts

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

icons:           ## remake the icon's PNGs from assets/icon.svg (macOS)
	scripts/icons.sh

screenshots:     ## redraw the app's screenshots in docs/images
	BRENNAN_SCREENSHOTS=$(CURDIR)/docs/images $(GO) test -count=1 -run TestScreenshots ./internal/ui

cover: test      ## write and open the HTML coverage report
	$(GO) tool cover -html=coverage.gate.out -o coverage.html
	@open coverage.html 2>/dev/null || xdg-open coverage.html

SHELL_SCRIPTS := scripts/*.sh scripts/pre-commit scripts/commit-msg ffmpeg/*.sh

shell-scripts:   ## list the shell scripts that shellcheck checks (CI uses this)
	@echo $(SHELL_SCRIPTS)

lint:            ## gofmt check, go vet, golangci-lint, shellcheck
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	golangci-lint run
	shellcheck $(SHELL_SCRIPTS)

fmt:             ## format the code
	golangci-lint fmt

check: lint test ## everything CI runs

licenses:        ## write THIRD_PARTY_LICENSES.txt (licence notices for the binaries)
	scripts/third-party-licenses.sh >THIRD_PARTY_LICENSES.txt.tmp
	mv THIRD_PARTY_LICENSES.txt.tmp THIRD_PARTY_LICENSES.txt

# Our ffmpeg build for this machine (ffmpeg/build.sh TARGET ffmpeg/out/TARGET).
FFMPEG_DIR ?= ffmpeg/out/$(FFMPEG_TARGET)

dist: licenses   ## build and package for this machine into dist/ (edge and release builds)
	GO="$(GO)" LDFLAGS="$(LDFLAGS)" APP_LDFLAGS="$(APP_LDFLAGS)" FFMPEG_DIR="$(FFMPEG_DIR)" \
	  APP_VERSION="$(or $(BRENNAN_VERSION),$(DEFAULT_VERSION))" scripts/package.sh

hooks:           ## install the git pre-commit and commit-msg hooks
	ln -sf ../../scripts/pre-commit .git/hooks/pre-commit
	ln -sf ../../scripts/commit-msg .git/hooks/commit-msg

clean:           ## remove build and coverage output
	rm -rf bin dist coverage.out coverage.gate.out coverage.html THIRD_PARTY_LICENSES.txt THIRD_PARTY_LICENSES.txt.tmp
