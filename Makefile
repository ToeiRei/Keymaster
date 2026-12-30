.PHONY: fmt vet lint test e2e fuzz fuzz-parsers check staticcheck vulncheck fix housekeeping notice build release install clean tags proto web

# Versioning
VERSION ?= dev
GO_BUILD=go build
MODULE=github.com/toeirei/keymaster/v2
ANALYZER_TOOL=go tool -modfile=tools/analyzers/go.mod
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ 2>/dev/null)
VERSION_LDFLAGS=-X '$(MODULE)/buildvars.Version=$(VERSION)' -X '$(MODULE)/buildvars.Commit=$(GIT_COMMIT)' -X '$(MODULE)/buildvars.Date=$(BUILD_DATE)'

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

# The real program against SSH servers in Docker; see internal/e2e/README.md
e2e:
	go vet -composites=false -tags e2e ./internal/e2e
	go test -tags e2e -count=1 -timeout 15m ./internal/e2e

# Weird names against the same servers, e.g. overnight: make fuzz FUZZTIME=8h
FUZZTIME ?= 10m
fuzz:
	KEYMASTER_E2E_FUZZ=$(FUZZTIME) go test -tags e2e -count=1 -parallel 8 -timeout 0 -run TestWeirdNames ./internal/e2e

# Everything that reads what hosts, backups and other sides send, FUZZTIME each
fuzz-parsers:
	set -e; for p in $$(git grep -l '^func Fuzz' -- '*_test.go' | xargs -n1 dirname | sort -u); do \
		for f in $$(grep -ho '^func Fuzz[A-Za-z]*' $$p/*_test.go | cut -c6-); do \
			go test -run '^$$' -fuzz "^$$f$$" -fuzztime $(FUZZTIME) ./$$p; done; done

staticcheck:
	$(ANALYZER_TOOL) staticcheck ./...

vulncheck:
	$(ANALYZER_TOOL) govulncheck ./...

fix:
	go fix ./...

# Generate the code of api/rpc from its proto files
proto:
	cd api/rpc && go tool -modfile=../../tools/proto/go.mod buf generate

# Check, test and build the user interfaces for browsers (needs Node). What it
# makes is committed, so nothing else needs Node.
web:
	cd web && npm ci --ignore-scripts --no-fund --no-audit
	cd api/rpc && go tool -modfile=../../tools/proto/go.mod buf generate --template buf.gen.web.yaml
	cd web && npm run check && npm test && npm run build

notice:
	bash scripts/gen_notice.sh

# Build and vet the tag combinations (the default build has everything), and
# test what is special about a client-only build
FRONTEND_TAGS=nocli notui nogui notui,nogui nocli,notui nocli,nogui
TAGS=$(FRONTEND_TAGS) noadmin noserver $(FRONTEND_TAGS:%=noserver,%)
tags:
	@for t in $(TAGS); do \
		echo "tags $$t"; \
		go build -tags "$$t" -o /dev/null . && go vet -composites=false -tags "$$t" ./ui/cli/ || exit 1; \
	done
	go test -tags noserver -run ClientOnly ./ui/cli/

housekeeping: fmt fix vet lint staticcheck vulncheck tags test
	@echo "Housekeeping complete."

check: fmt vet lint test

# Build profile from build/profiles.yaml: full (default), tui, cli, server or client.
# The recipes stop if the profile does not resolve.
PROFILE ?= full
BUILD_TAGS=tags=$$(go run ./tools/buildtags $(PROFILE)) &&

# Build (debug/dev)
build:
	$(BUILD_TAGS) $(GO_BUILD) -tags "$$tags" -o $(BIN_NAME) .

# Release (stripped, versioned)
release:
	@mkdir -p dist
	$(BUILD_TAGS) $(GO_BUILD) -tags "$$tags" -ldflags "-s -w $(VERSION_LDFLAGS)" -o $(RELEASE_BIN) .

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
