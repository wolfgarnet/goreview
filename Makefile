# Builds goreview on Linux, macOS and Windows (GNU make).
#
#   make            build for this machine
#   make test       run the tests
#   make check      vet and test
#   make run ARGS="-C ../repo master...HEAD"
#   make buildall   release binaries for every platform this machine can build, in dist/
#
# Linux and macOS builds need cgo, so they only build on their own OS.
# Windows needs no cgo and cross-compiles from anywhere.

GO ?= go
DIST := dist
PACKAGE := ./cmd/goreview

# A local go.work may point at a sibling ebitenui checkout.
export GOWORK := off

# Strip symbols for smaller release binaries.
RELEASE_FLAGS := -trimpath -ldflags "-s -w"

ifeq ($(OS),Windows_NT)
  HOST := windows
  EXE := .exe
else
  HOST := $(shell uname -s | tr A-Z a-z)
  EXE :=
endif

HOST_ARCH := $(shell $(GO) env GOARCH)
BINARY := goreview$(EXE)

# cmd.exe keeps the quotes that a POSIX shell strips, so this tells which
# one runs the recipes. Windows make may use either.
ifeq ($(shell echo "x"),"x")
  REMOVE_FILE = if exist $(1) del /q /f $(1)
  REMOVE_DIR = if exist $(1) rmdir /s /q $(1)
else
  REMOVE_FILE = rm -f $(1)
  REMOVE_DIR = rm -rf $(1)
endif

.PHONY: all build install test vet check run clean buildall \
	linux macos macos-amd64 macos-arm64 macos-universal \
	windows windows-amd64 windows-arm64

all: build

build:
	$(GO) build -o $(BINARY) $(PACKAGE)

install:
	$(GO) install $(PACKAGE)

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

check: vet test

run:
	$(GO) run $(PACKAGE) $(ARGS)

clean:
	$(call REMOVE_FILE,$(BINARY))
	$(call REMOVE_DIR,$(DIST))

# Release binaries. go build creates the dist folder itself.

ifeq ($(HOST),linux)
buildall: linux windows
else ifeq ($(HOST),darwin)
buildall: macos-universal windows
else
buildall: windows
endif

linux:
ifneq ($(HOST),linux)
	$(error linux builds need cgo: run make linux on Linux)
endif
	$(GO) build $(RELEASE_FLAGS) -o $(DIST)/goreview-linux-$(HOST_ARCH) $(PACKAGE)

macos: macos-amd64 macos-arm64

macos-amd64 macos-arm64: export CGO_ENABLED := 1
macos-amd64 macos-arm64: export GOOS := darwin
macos-amd64: export GOARCH := amd64
macos-arm64: export GOARCH := arm64

macos-amd64 macos-arm64:
ifneq ($(HOST),darwin)
	$(error macOS builds need cgo: run make $@ on macOS)
endif
	$(GO) build $(RELEASE_FLAGS) -o $(DIST)/goreview-darwin-$(GOARCH) $(PACKAGE)

# One binary for Intel and Apple silicon.
macos-universal: macos
	lipo -create -output $(DIST)/goreview-darwin-universal \
		$(DIST)/goreview-darwin-amd64 $(DIST)/goreview-darwin-arm64

windows: windows-amd64 windows-arm64

windows-amd64 windows-arm64: export CGO_ENABLED := 0
windows-amd64 windows-arm64: export GOOS := windows
windows-amd64: export GOARCH := amd64
windows-arm64: export GOARCH := arm64

windows-amd64 windows-arm64:
	$(GO) build $(RELEASE_FLAGS) -o $(DIST)/goreview-windows-$(GOARCH).exe $(PACKAGE)
