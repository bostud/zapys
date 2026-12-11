# zapys developer commands. Run `make help` for the list.
SHELL := /bin/bash
.DEFAULT_GOAL := help

API_DIR := apps/api
WEB_DIR := apps/web
GOLANGCI_VERSION := v2.16.0
GOLANGCI := $(shell command -v golangci-lint 2>/dev/null || echo docker run --rm -v $(CURDIR)/$(API_DIR):/app -w /app golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint)
LOAD_ENV := set -a; [ -f .env ] && . ./.env; set +a
# HTTP e2e runner (github.com/bostud/go-api-tester), pinned for reproducibility.
GO_API_TESTER := github.com/bostud/go-api-tester@27fa01d467344becf081624270f20654c419f556
# Target of the e2e suites; override for staging/production checks.
E2E_APP_URL ?= http://localhost:8080

.PHONY: help dev up down test test-api test-web test-e2e test-e2e-http test-e2e-browser lint lint-api lint-web migrate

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

test-e2e: up test-e2e-http test-e2e-browser ## Full e2e against the compose stack (starts it first)

test-e2e-http: ## HTTP e2e (go-api-tester) against E2E_APP_URL
	GO_API_TESTER_ALIAS_APP=$(E2E_APP_URL) go run $(GO_API_TESTER) -dir e2e/http

test-e2e-browser: ## Browser-only PWA e2e (Playwright: offline, API cache, update)
	cd $(WEB_DIR) && E2E_BASE_URL=$(E2E_APP_URL) pnpm test:e2e

lint: lint-api lint-web ## All linters, formatters and typecheck

lint-api:
	cd $(API_DIR) && $(GOLANGCI) run ./...

lint-web:
	cd $(WEB_DIR) && pnpm lint && pnpm typecheck

migrate: ## Apply DB migrations to the local database
	@$(LOAD_ENV); cd $(API_DIR) && go run ./cmd/api migrate
