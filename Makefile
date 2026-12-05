BINARY  := apoc
PREFIX  ?= $(HOME)/.local
BINDIR  := $(PREFIX)/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build test test-short vet fmt install uninstall clean golden

all: build

## build: compile ./bin/apoc
build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/$(BINARY) ./cmd/apoc

## test: vet and run the test suite (includes headless-Chromium tests)
test: vet
	go test ./...

## test-short: skip the tests that start Chromium
test-short: vet
	go test -short ./...

vet:
	go vet ./...

fmt:
	gofmt -s -w .

## golden: regenerate render golden files after an intended output change
golden:
	go test ./internal/render -run TestGolden -update

## install: install to $(BINDIR) (default ~/.local/bin; PREFIX=/usr/local for system-wide)
install: build
	install -Dm755 bin/$(BINARY) $(DESTDIR)$(BINDIR)/$(BINARY)

uninstall:
	rm -f $(DESTDIR)$(BINDIR)/$(BINARY)

clean:
	rm -rf bin
