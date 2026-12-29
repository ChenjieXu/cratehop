# Run from the repository root with GNU Make and a POSIX shell.
.PHONY: setup bindings frontend check race build smoke live cli planner release-check candidate

PYTHON ?= python3
CANDIDATE_DIR ?= build/bin/candidate

GOOS_HOST := $(shell go env GOHOSTOS)
ifeq ($(GOOS_HOST),darwin)
# Match the SDK to the active Xcode toolchain unless the user selected one.
export SDKROOT ?= $(shell xcrun --sdk macosx --show-sdk-path)
# Match the deployment target declared by build/darwin/Info.plist.
export CGO_CFLAGS ?= -O2 -g -mmacosx-version-min=13.0
export CGO_LDFLAGS ?= -O2 -g -mmacosx-version-min=13.0
endif

setup:
	go mod download
	cd frontend && npm ci --registry=https://registry.npmjs.org --replace-registry-host=always

# Go embeds frontend/dist while generating the bindings needed by Vite.
bindings:
	mkdir -p frontend/dist
	touch frontend/dist/.keep
	wails generate module

frontend: bindings
	cd frontend && npm run build

check: frontend
	@unformatted=$$(gofmt -l *.go cmd internal) || exit 1; \
	if [ -n "$$unformatted" ]; then echo "$$unformatted"; exit 1; fi
	go mod verify
	go vet ./...
	go vet -tags docker_e2e ./internal/transfer
	GOOS=js GOARCH=wasm go vet ./cmd/planner
	go test ./...
	cd frontend && npm test

race: frontend
	go test -race ./...

# Override WAILS_FLAGS for another installed WebKitGTK version.
ifeq ($(GOOS_HOST),linux)
WAILS_FLAGS ?= -tags webkit2_41
endif

build: frontend
	wails build -m -s -skipbindings -skipembedcreate -nosyncgomod -trimpath $(WAILS_FLAGS)

# Run in a desktop session, or use xvfb-run -a make smoke on Linux.
SMOKE_TAGS := production,desktop
ifeq ($(GOOS_HOST),linux)
SMOKE_TAGS := $(SMOKE_TAGS),webkit2_41
endif
ifeq ($(GOOS_HOST),darwin)
smoke: export CGO_LDFLAGS += -framework UniformTypeIdentifiers
endif
smoke: frontend
	go test -v -count=1 -tags "$(SMOKE_TAGS)" -run '^TestDesktopBridge$$' . -args -desktop-smoke

# Opt in with an explicit local Unix socket. Creates and removes one random tag.
live:
	@case "$$DOCKER_HOST" in unix:///*) ;; *) echo "Set DOCKER_HOST to a local unix:/// socket"; exit 1;; esac
	CRATEHOP_LIVE_DOCKER=1 go test -race -tags docker_e2e ./internal/transfer -run '^TestLiveDocker$$' -count=1 -timeout 3m -v

# CLI and offline preview can each be built without the desktop frontend.
cli:
	go build -trimpath -o build/bin/cli/cratehop$(shell go env GOEXE) ./cmd/cratehop

planner:
	$(PYTHON) -B scripts/planner.py --output build/bin/CrateHop-planner.html

release-check:
	$(PYTHON) -B scripts/release.py check
	$(PYTHON) -B -m unittest discover -s scripts -p 'test_*.py'

# From a clean checkout after setup. Produces local files only.
candidate: check race release-check
	$(PYTHON) -B scripts/release.py prepare --output "$(CANDIDATE_DIR)"
