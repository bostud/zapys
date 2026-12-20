# Proposal

## Why

Перше розгортання zapys заблоковане: опублікований `bostud/deploys@v1` читає секрети з Infisical, але машинна ідентичність у workflows не задана (`INFISICAL_IDENTITY_ID: ""`), тож кожен деплой падає на перевірці входів. Інструкції [first-deploy.md](../../../docs/first-deploy.md) і [deployment.md](../../../docs/deployment.md) уже описують цільову схему з Google Secret Manager: один Google Cloud project тримає і OAuth client входу, і секрети, а GitHub Actions отримує доступ через Workload Identity Federation без статичних ключів. Замість доналаштування Infisical переходимо одразу на цю схему, щоб не тримати два сховища секретів і не розходитися з документацією.

## What Changes

- **`bostud/deploys` `v2`** (окремий репозиторій, новий тег; `v1` лишається для застосунків, що ще не перейшли):
  - `deploy.yml`, `build-push.yml`, `server.yml` автентифікуються в Google Cloud через WIF (`GCP_WORKLOAD_IDENTITY_PROVIDER`, `GCP_PROJECT_ID` у workflows, не секрети) і читають секрети з Secret Manager замість Infisical;
  - доступ до сервера: окремі секрети `vps-ssh-host`, `vps-ssh-user`, `vps-ssh-key`, `vps-ssh-known-hosts`, `ghcr-read-token`; Traefik: `traefik-env`; `.env` застосунку: секрет, названий у новому input `env-secret`;
  - **BREAKING** для викликачів: inputs `infisical-project`, `infisical-env`, `infisical-path` прибрано, `deploy.yml` вимагає `env-secret`, `build-push.yml` приймає необов'язковий `env-secret`;
  - **BREAKING** у поведінці: `vps-ssh-known-hosts` і `ghcr-read-token` стають обов'язковими (Secret Manager не відрізняє відсутній секрет від забороненого, а довіра до ключа з `ssh-keyscan` більше не потрібна).
- **zapys**:
  - `.github/workflows/deploy.yml` викликає `bostud/deploys/.github/workflows/deploy.yml@v2` з `env-secret: zapys-env` замість `infisical-*`;
  - вимогу «Секрети доступу до сервера» в `delivery-pipeline` переписано під Secret Manager; сценарій «Відбиток не задано» тепер означає помилку, а не попередження;
  - коментарі в `deploy/compose.yaml`, `deploy/remote/deploy.sh`, `deploy-manual.yml`, `.env.example`, `deploy/test/deploy_test.sh` і банери «Цільова схема» в `docs/` більше не згадують Infisical;
  - нове ADR про сховище секретів розгортання.

## Capabilities

### New Capabilities

### Modified Capabilities
- `delivery-pipeline`: вимога «Секрети доступу до сервера» — сховище Google Secret Manager через Workload Identity Federation замість Infisical, обов'язковий відбиток ключа сервера, назви секретів.

## Impact

- **Репозиторії:** `bostud/deploys` (workflows, тести, `docs/infisical.md` → документ про Secret Manager, README, шаблон `templates/app/deploy.yml`), zapys (workflow, коментарі, specs, docs, ADR).
- **Зовнішні системи:** Google Cloud project із Secret Manager, WIF-пулом `github` і provider-ом `github-actions` (ручне налаштування за first-deploy.md §4); Infisical для zapys більше не використовується.
- **GitHub:** environment `production` у zapys обов'язковий: його назва входить у `sub` токена, за яким видано доступ до `zapys-env`. Секретів у репозиторіях не з'являється.
- **Інші застосунки на VPS:** лишаються на `deploys@v1`, доки не перейдуть самі; `server.yml` (Traefik) з гілки `main` читатиме вже Secret Manager, тож `traefik-env` і `vps-ssh-*` мають існувати до push у `bostud/deploys`.
- **Код застосунку** (API, web) не змінюється.
