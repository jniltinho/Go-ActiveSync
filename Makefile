MODULE   := github.com/jniltinho/go-activesync
BIN_DIR  := bin
SERVER   := $(BIN_DIR)/go-activesync-server
CLIENT   := $(BIN_DIR)/go-activesync-client

GO       := go
GOFLAGS  := -trimpath
LDFLAGS  := -ldflags "-s -w"

.PHONY: all build build-server build-client test test-verbose clean run lint tidy help

## all: Build both server and client binaries
all: build

## build: Build server and client binaries into ./bin/
build: $(SERVER) $(CLIENT)

$(SERVER): $(shell find cmd/server pkg internal -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) $(LDFLAGS) -o $(SERVER) ./cmd/server/

$(CLIENT): $(shell find cmd/client pkg -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) $(LDFLAGS) -o $(CLIENT) ./cmd/client/

## build-server: Build only the server binary
build-server:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) $(LDFLAGS) -o $(SERVER) ./cmd/server/

## build-client: Build only the client binary
build-client:
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) $(LDFLAGS) -o $(CLIENT) ./cmd/client/

## test: Run all tests
test:
	$(GO) test ./... -timeout 30s

## test-verbose: Run all tests with verbose output
test-verbose:
	$(GO) test ./... -v -timeout 30s

## test-wbxml: Run WBXML codec tests only
test-wbxml:
	$(GO) test ./pkg/wbxml/... -v

## run: Start the server on :8080 (uses ./config.toml or defaults)
run: build-server
	$(SERVER) serve --addr :8080 --log debug

## run-tls: Start the server on :8443 with TLS (requires cert.pem + key.pem)
run-tls: build-server
	$(SERVER) serve --addr :8443 --tls-cert cert.pem --tls-key key.pem --log info

## validate: Validate config.toml
validate: build-server
	$(SERVER) validate-config

## version: Print server version
version: build-server
	$(SERVER) version

## lint: Run golangci-lint (install it first: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)
lint:
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint not found; skipping"; exit 0; }
	golangci-lint run ./...

## tidy: Run go mod tidy
tidy:
	$(GO) mod tidy

## clean: Remove built binaries
clean:
	rm -rf $(BIN_DIR)

## cross: Build for Linux, macOS, and Windows (amd64)
cross:
	@mkdir -p $(BIN_DIR)
	GOOS=linux   GOARCH=amd64 $(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/go-activesync-server-linux-amd64  ./cmd/server/
	GOOS=darwin  GOARCH=amd64 $(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/go-activesync-server-darwin-amd64 ./cmd/server/
	GOOS=windows GOARCH=amd64 $(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/go-activesync-server-windows-amd64.exe ./cmd/server/
	GOOS=linux   GOARCH=amd64 $(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/go-activesync-client-linux-amd64  ./cmd/client/
	GOOS=darwin  GOARCH=amd64 $(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/go-activesync-client-darwin-amd64 ./cmd/client/
	GOOS=windows GOARCH=amd64 $(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BIN_DIR)/go-activesync-client-windows-amd64.exe ./cmd/client/

## vet: Run go vet
vet:
	$(GO) vet ./...

## help: Show this help
help:
	@grep -E '^## ' Makefile | sed 's/## //'
