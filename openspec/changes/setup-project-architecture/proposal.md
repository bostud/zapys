# Proposal

## Why

Репозиторій zapys порожній: немає коду, структури, тестів чи конвеєра доставки. Перш ніж додавати першу бізнес-функцію, потрібен скелет, у якому TDD, модульність і автоматичне розгортання закладені з першого коміту. Додати їх пізніше значно дорожче, ніж закласти одразу.

## What Changes

- Монорепозиторій із двома застосунками: `apps/api` (Go, модульний моноліт) і `apps/web` (TypeScript, React + Vite, PWA).
- Гексагональна структура (ports & adapters) для кожного модуля API. Модулі ізольовані, межі між ними перевіряє автоматичний архітектурний тест.
- Уся конфігурація береться зі змінних оточення через єдиний типізований пакет `config`. Якщо обов'язкової змінної немає, застосунок не стартує (fail-fast).
- Підключення PostgreSQL (з міграціями) і Redis як інфраструктурних адаптерів.
- Ендпоінти liveness і readiness для API.
- PWA-оболонка вебзастосунку: manifest, service worker, встановлюваність, офлайн-оболонка, runtime-конфігурація без перезбирання образу.
- Docker-образи для `api` і `web`, `docker compose` для локальної розробки, staging і production.
- GitHub Actions:
  - тести на кожен PR;
  - push у `dev` розгортає на staging;
  - push у `main` розгортає на production (VPS через SSH, образи в GHCR).
- Чотири ADR у `docs/adr/`: модульний моноліт у монорепо, гексагональна архітектура, ізоляція модулів, конфігурація через env.
- Процес TDD: тести пишуться першими, CI не пропускає зміни з тестами, що падають.

## Capabilities

### New Capabilities
- `app-configuration`: завантаження, валідація та fail-fast поведінка конфігурації з env для API і вебзастосунку.
- `service-health`: ендпоінти liveness і readiness API та перевірка залежностей (PostgreSQL, Redis).
- `web-pwa-shell`: встановлювана PWA-оболонка, офлайн-поведінка, оновлення service worker, runtime-конфігурація вебзастосунку.
- `container-runtime`: Docker-образи, оточення compose (local, staging, production), запуск міграцій перед стартом API.
- `delivery-pipeline`: CI-перевірки (лінтери, тести, архітектурний тест, збирання), гілкова модель `dev` → staging і `main` → production, розгортання та відкат.

### Modified Capabilities
<!-- Немає: у проєкті ще немає специфікацій. -->

## Impact

- **Код:** нові `apps/api`, `apps/web`, `deploy/`, `.github/workflows/`, `docs/adr/`, кореневі `Makefile`, `compose.yaml`, `.env.example`.
- **Залежності (API):** Go stdlib `net/http`, `pgx/v5`, `goose`, `go-redis/v9`, `testcontainers-go`, `golangci-lint`.
- **Залежності (web):** React, Vite, `vite-plugin-pwa`, Vitest, Testing Library, MSW, Playwright (лише браузерні сценарії PWA), ESLint, pnpm.
- **E2E (HTTP):** [go-api-tester](https://github.com/bostud/go-api-tester), зафіксований на коміті.
- **Інфраструктура:** GitHub Container Registry, GitHub Environments `staging` і `production` із SSH-секретами, VPS з Docker і Caddy як edge-проксі з автоматичним TLS.
- **Процес:** дві довгоживучі гілки, `dev` і `main`, обидві захищені обов'язковим зеленим CI. Робота йде через PR у `dev`, реліз робиться через PR `dev` → `main`.
