# Run from the repository root with GNU Make and a POSIX shell.
.PHONY: setup bindings frontend check race build

GOOS_HOST := $(shell go env GOHOSTOS)
ifeq ($(GOOS_HOST),darwin)
# Match the SDK to the active Xcode toolchain unless the user selected one.
export SDKROOT ?= $(shell xcrun --sdk macosx --show-sdk-path)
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
	@unformatted=$$(gofmt -l *.go */*.go internal/*/*.go) || exit 1; \
	if [ -n "$$unformatted" ]; then echo "$$unformatted"; exit 1; fi
	go mod verify
	go vet ./...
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
