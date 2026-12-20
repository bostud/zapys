# zapys developer commands. Run `make help` for the list, `make doctor` first.
SHELL := /bin/bash
.DEFAULT_GOAL := help

API_DIR := apps/api
WEB_DIR := apps/web
# Go toolchain; override if `go` on PATH is broken: make <target> GO=/usr/local/go/bin/go
GO ?= go
GOLANGCI_VERSION := v2.16.0
GOLANGCI := $(shell command -v golangci-lint 2>/dev/null || echo docker run --rm -v $(CURDIR)/$(API_DIR):/app -w /app golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint)
LOAD_ENV := set -a; . ./.env; set +a
# HTTP e2e runner (github.com/bostud/go-api-tester), pinned for reproducibility.
GO_API_TESTER := github.com/bostud/go-api-tester@27fa01d467344becf081624270f20654c419f556
# Target of the e2e suites; override for staging/production checks.
E2E_APP_URL ?= http://localhost:8080

# Deployment checks (deploy/test): pinned tool images, only Docker is required.
ACTIONLINT_IMAGE := rhysd/actionlint:1.7.12
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.12.0
YQ_IMAGE := mikefarah/yq:4.55.1
TRAEFIK_IMAGE := traefik:v3.8.2

.PHONY: help doctor check-go dev up down test test-api test-web test-e2e test-e2e-http test-e2e-browser lint lint-api lint-web lint-deploy test-deploy test-ci migrate

help: ## Show available targets
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-17s\033[0m %s\n", $$1, $$2}'

doctor: ## Check that this machine can run the project
	@scripts/doctor.sh "$(GO)"

# First run: local settings come from the committed example (dev defaults).
.env:
	cp .env.example .env
	@echo "Created .env from .env.example (local development defaults)."

# Fail loudly instead of "passing" when the Go toolchain does not actually run.
check-go:
	@out="$$($(GO) version 2>&1)"; case "$$out" in "go version go1."*) ;; \
	  *) echo "Go is not working: '$(GO) version' printed '$$out'. Run 'make doctor' or pass GO=/path/to/go." >&2; exit 1 ;; esac

dev: .env check-go ## Postgres, Redis and mock sign-in in Docker, API (go run) and web (Vite) locally
	docker compose up -d --wait postgres redis oidc
	$(MAKE) migrate
	@$(LOAD_ENV); trap 'kill 0' EXIT; \
	  (cd $(API_DIR) && $(GO) run ./cmd/api serve) & \
	  (cd $(WEB_DIR) && pnpm dev) & \
	  wait

up: .env ## Build and start the full stack in Docker (compose.yaml)
	docker compose up -d --build --wait
	@echo "Stack is up: http://localhost:$${WEB_PORT:-8080}"

down: ## Stop the full stack (volumes are kept)
	docker compose down

test: test-api test-web ## Run all API and web tests

test-api: check-go ## Go unit, integration (testcontainers) and architecture tests
	cd $(API_DIR) && $(GO) test -race -count=1 ./...

test-web: ## Vitest
	cd $(WEB_DIR) && pnpm test

test-e2e: up test-e2e-http test-e2e-browser ## Full e2e against the compose stack (starts it first)

test-e2e-http: check-go ## HTTP e2e (go-api-tester) against E2E_APP_URL
	GO_API_TESTER_ALIAS_APP=$(E2E_APP_URL) $(GO) run $(GO_API_TESTER) -dir e2e/http

test-e2e-browser: ## Browser-only PWA e2e (Playwright: offline, API cache, update)
	cd $(WEB_DIR) && pnpm exec playwright install chromium && E2E_BASE_URL=$(E2E_APP_URL) pnpm test:e2e

lint: lint-api lint-web ## All linters, formatters and typecheck

lint-api:
	cd $(API_DIR) && $(GOLANGCI) run ./...

lint-web:
	cd $(WEB_DIR) && pnpm lint && pnpm typecheck

lint-deploy: ## Lint workflows, deploy scripts and the deploy compose file (Traefik labels)
	ACTIONLINT_IMAGE=$(ACTIONLINT_IMAGE) SHELLCHECK_IMAGE=$(SHELLCHECK_IMAGE) YQ_IMAGE=$(YQ_IMAGE) deploy/test/lint.sh

test-deploy: ## Run the server deploy script against a simulated server in Docker
	TRAEFIK_IMAGE=$(TRAEFIK_IMAGE) deploy/test/deploy_test.sh

test-ci: ## Test the CI helper scripts in deploy/ci (bash and git only, fast)
	deploy/test/ci_test.sh

migrate: .env check-go ## Apply DB migrations to the local database
	@$(LOAD_ENV); cd $(API_DIR) && $(GO) run ./cmd/api migrate
