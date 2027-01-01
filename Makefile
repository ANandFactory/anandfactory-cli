BIN       := anandfactory
GO_ENV    := GOTOOLCHAIN=auto
REPO      := ANandFactory/anandfactory-cli
CRED_FILE := ~/.git-credentials-beastoin

.PHONY: build build-mac build-windows build-all check vet test fmt deploy deploy-mac deploy-all release tag help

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

tag: ## Tag a new version (usage: make tag V=v0.2.0)
	@test -n "$(V)" || (echo "usage: make tag V=v0.2.0" && exit 1)
	git tag $(V)
	git push origin $(V)
	@echo "tagged $(V)"

release: build-all ## Tag + GitHub Release with binaries (usage: make release V=v0.2.0)
	@test -n "$(V)" || (echo "usage: make release V=v0.2.0" && exit 1)
	git tag $(V)
	git push origin $(V)
	@TOKEN=$$(grep 'anandfactory-cli' $(CRED_FILE) | sed 's|https://[^:]*:\([^@]*\)@.*|\1|') && \
	RELEASE_ID=$$(curl -sf -X POST \
	  -H "Authorization: Bearer $$TOKEN" \
	  -H "Accept: application/vnd.github+json" \
	  "https://api.github.com/repos/$(REPO)/releases" \
	  -d '{"tag_name":"$(V)","name":"$(V)","draft":false,"prerelease":false}' \
	  | grep '"id":' | head -1 | sed 's/.*"id": \([0-9]*\).*/\1/') && \
	echo "release $$RELEASE_ID — uploading binaries..." && \
	curl -sf -X POST \
	  -H "Authorization: Bearer $$TOKEN" \
	  -H "Content-Type: application/octet-stream" \
	  "https://uploads.github.com/repos/$(REPO)/releases/$$RELEASE_ID/assets?name=$(BIN)-linux-amd64" \
	  --data-binary @$(BIN) > /dev/null && echo "  linux-amd64 ✓" && \
	curl -sf -X POST \
	  -H "Authorization: Bearer $$TOKEN" \
	  -H "Content-Type: application/octet-stream" \
	  "https://uploads.github.com/repos/$(REPO)/releases/$$RELEASE_ID/assets?name=$(BIN)-darwin-arm64" \
	  --data-binary @$(BIN)-darwin-arm64 > /dev/null && echo "  darwin-arm64 ✓" && \
	curl -sf -X POST \
	  -H "Authorization: Bearer $$TOKEN" \
	  -H "Content-Type: application/octet-stream" \
	  "https://uploads.github.com/repos/$(REPO)/releases/$$RELEASE_ID/assets?name=$(BIN)-windows-amd64.exe" \
	  --data-binary @$(BIN).exe > /dev/null && echo "  windows-amd64 ✓" && \
	echo "released $(V) → https://github.com/$(REPO)/releases/tag/$(V)"
