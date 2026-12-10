# zapys developer commands. Run `make help` for the list.
SHELL := /bin/bash
.DEFAULT_GOAL := help

API_DIR := apps/api
WEB_DIR := apps/web
GOLANGCI_VERSION := v2.16.0
GOLANGCI := $(shell command -v golangci-lint 2>/dev/null || echo docker run --rm -v $(CURDIR)/$(API_DIR):/app -w /app golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint)
LOAD_ENV := set -a; [ -f .env ] && . ./.env; set +a

.PHONY: help dev up down test test-api test-web test-e2e lint lint-api lint-web migrate

help: ## Show available targets
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

dev: ## Postgres+Redis in Docker, API (go run) and web (Vite) locally
	docker compose up -d --wait postgres redis
	$(MAKE) migrate
	@$(LOAD_ENV); trap 'kill 0' EXIT; \
	  (cd $(API_DIR) && go run ./cmd/api serve) & \
	  (cd $(WEB_DIR) && pnpm dev) & \
	  wait

up: ## Build and start the full stack in Docker (compose.yaml)
	docker compose up -d --build --wait

down: ## Stop the full stack (volumes are kept)
	docker compose down

test: test-api test-web ## Run all API and web tests

test-api: ## Go unit, integration (testcontainers) and architecture tests
	cd $(API_DIR) && go test -race -count=1 ./...

test-web: ## Vitest
	cd $(WEB_DIR) && pnpm test

test-e2e: ## Playwright against the compose stack
	cd $(WEB_DIR) && pnpm test:e2e

lint: lint-api lint-web ## All linters, formatters and typecheck

lint-api:
	cd $(API_DIR) && $(GOLANGCI) run ./...

lint-web:
	cd $(WEB_DIR) && pnpm lint && pnpm typecheck

migrate: ## Apply DB migrations to the local database
	@$(LOAD_ENV); cd $(API_DIR) && go run ./cmd/api migrate
