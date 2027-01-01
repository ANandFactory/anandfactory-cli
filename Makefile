BIN     := anandfactory
GO_ENV  := GOTOOLCHAIN=auto

.PHONY: build build-mac build-windows check vet test fmt deploy deploy-mac help

help: ## Show this help
	@grep -E '^[a-z].*:.*##' $(MAKEFILE_LIST) | sort | awk -F ':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

build: ## Build CLI for linux/amd64
	$(GO_ENV) CGO_ENABLED=0 go build -o $(BIN) .

build-mac: ## Build CLI for darwin/arm64
	$(GO_ENV) GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o $(BIN)-darwin-arm64 .

build-windows: ## Build CLI for windows/amd64
	$(GO_ENV) GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o $(BIN).exe .

build-all: build build-mac build-windows ## Build for all platforms

check: vet test ## Vet + test

vet: ## Run go vet
	$(GO_ENV) go vet .

test: ## Run tests
	$(GO_ENV) go test ./...

fmt: ## Format all Go files
	gofmt -w *.go

deploy: build ## Deploy to triassic-4
	scp $(BIN) dedicated-ubuntu-triassic-4:/opt/anandfactory/bin/$(BIN)

deploy-mac: build-mac ## Deploy to Mac Mini
	scp $(BIN)-darwin-arm64 beastoin-agents-f1-mac-mini:/opt/anandfactory/bin/$(BIN)

deploy-all: deploy deploy-mac ## Deploy to all targets
