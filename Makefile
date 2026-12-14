# AriDeck developer tasks. Run "make help" for the list.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
COMPOSE := docker compose -f deploy/docker-compose.yml

.PHONY: help all web build test test-web vet lint run dev-up dev-down integration clean

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-12s %s\n",$$1,$$2}'

all: web build ## Build the UI, then the binary with the UI inside

web: ## Build the React app into web/dist
	cd web && npm ci && npm run build

build: ## Build bin/arideck (run "make web" first to include the UI)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/arideck ./cmd/arideck

test: ## Go unit tests with the race detector
	go test -race -cover ./...

test-web: ## Frontend type check and unit tests
	cd web && npm run typecheck && npm test

vet: ## go vet
	go vet ./...

lint: ## golangci-lint (install: https://golangci-lint.run)
	golangci-lint run

run: build ## Run locally with .env and an optional arideck.yaml
	./bin/arideck

dev-up: ## Start Asterisk 24 and AriDeck in Docker (needs deploy/.env)
	$(COMPOSE) up --build -d

dev-down: ## Stop the Docker dev stack
	$(COMPOSE) down

integration: ## Integration tests against the Docker Asterisk (make dev-up first)
	set -a; . deploy/.env; set +a; \
	ARIDECK_ARI_URL=http://127.0.0.1:8088/ari ARIDECK_ARI_PASSWORD=$$ARI_PASSWORD \
	go test -tags integration -count=1 -v ./test/integration/...

clean: ## Remove build output
	rm -rf bin web/dist/assets web/dist/index.html
