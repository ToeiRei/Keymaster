.PHONY: fmt vet lint test check staticcheck vulncheck fix housekeeping notice build release install clean

# Versioning
VERSION ?= dev
GO_BUILD=go build
MODULE=github.com/toeirei/keymaster/v2
ANALYZER_TOOL=go tool -modfile=tools/analyzers/go.mod
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ 2>/dev/null)
VERSION_LDFLAGS=-X 'main.version=$(VERSION)' -X '$(MODULE)/ui/cli.version=$(VERSION)' -X '$(MODULE)/ui/cli.gitCommit=$(GIT_COMMIT)' -X '$(MODULE)/ui/cli.buildDate=$(BUILD_DATE)' -X '$(MODULE)/buildvars.Version=$(VERSION)'

ifeq ($(OS),Windows_NT)
BIN_NAME=keymaster.exe
RELEASE_BIN=dist/keymaster.exe
else
BIN_NAME=keymaster
RELEASE_BIN=dist/keymaster
endif

fmt:
	gofmt -s -w .

vet:
	go vet -composites=false ./...

lint:
	$(ANALYZER_TOOL) golangci-lint run ./...

test:
	go test ./... -v -race


staticcheck:
	$(ANALYZER_TOOL) staticcheck ./...

vulncheck:
	$(ANALYZER_TOOL) govulncheck ./...

fix:
	go fix ./...

notice:
	bash scripts/gen_notice.sh

housekeeping: fmt fix vet lint staticcheck vulncheck test
	@echo "Housekeeping complete."

check: fmt vet lint test

# Build (debug/dev)
build:
	$(GO_BUILD) -o $(BIN_NAME) .

# Release (stripped, versioned)
release:
	@mkdir -p dist
	$(GO_BUILD) -ldflags "-s -w $(VERSION_LDFLAGS)" -o $(RELEASE_BIN) .

# Install to $GOBIN, $GOPATH/bin, or /usr/local/bin
install: build
	@if [ -n "$$GOBIN" ]; then \
		cp $(BIN_NAME) "$$GOBIN/$(BIN_NAME)" && echo "Installed to $$GOBIN/$(BIN_NAME)"; \
	elif [ -n "$$GOPATH" ]; then \
		cp $(BIN_NAME) "$$GOPATH/bin/$(BIN_NAME)" && echo "Installed to $$GOPATH/bin/$(BIN_NAME)"; \
	else \
		cp $(BIN_NAME) /usr/local/bin/$(BIN_NAME) 2>/dev/null && echo "Installed to /usr/local/bin/$(BIN_NAME)" || echo "Copy to /usr/local/bin failed (try sudo)"; \
	fi

clean:
	rm -f $(BIN_NAME)
	rm -rf dist
