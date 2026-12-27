# Tasks

## 1. `bostud/deploys`: каркас тестів вбудованих кроків

- [x] 1.1 У `~/projects/personal/deploys` створити `tests/secrets_test.sh` і ціль `make test-secrets` (входить у `make test`): функція, що дістає `run:` кроку за назвою з workflow-файлу (`yq` у Docker із закріпленим образом поруч з `ACTIONLINT_IMAGE`), тимчасовий `HOME`/`RUNNER_TEMP`/`GITHUB_ENV`/`GITHUB_OUTPUT`, підставні `gcloud`, `ssh`, `scp` у `PATH`, які пишуть виклики в журнал, і `assert_*`. Поки один тест-заглушка на наявний крок `v1`. Перевірка: `make test-secrets` зелений і не лишає файлів поза тимчасовим каталогом

## 2. `bostud/deploys`: `deploy.yml` на Secret Manager

- [x] 2.1 Написати тести, що падають: крок «Server access» `deploy.yml` за наявних у підставному `gcloud` п'яти секретів пише `~/.ssh/id_deploy` (`600`), `~/.ssh/known_hosts` зі значення `vps-ssh-known-hosts`, `~/.ssh/config` з `StrictHostKeyChecking yes`, файл токена GHCR (`600`), виводить `::add-mask::` для кожного рядка ключа й для токена і не кладе секретних значень у `$GITHUB_ENV`; без `vps-ssh-key` і `vps-ssh-known-hosts` завершується з помилкою, що називає обидва, а журнал `ssh`/`scp` порожній; викликів `ssh-keyscan` немає. Реалізувати крок за design рішеннями 1, 3–5. Перевірка: тести зелені
- [x] 2.2 Написати тести, що падають: з `env-secret: zapys-env` крок «App settings» пише `$RUNNER_TEMP/app.env` (`600`) з останньої версії секрету; крок «Health URL» з `health-url: https://${APP_DOMAIN}/api/readyz` дає outputs `url` і `origin`; секрет, якого `gcloud` не віддає, завершує крок помилкою з його назвою; `.env` з синтаксичною помилкою завершує крок помилкою з назвою секрету без друку вмісту (у stdout/stderr немає значень файлу). Реалізувати. Перевірка: тести зелені
- [x] 2.3 У `deploy.yml`: `env:` з порожніми `GCP_WORKLOAD_IDENTITY_PROVIDER` і `GCP_PROJECT_ID`, перевірка їх у «Validate inputs» (тест: порожні → помилка з назвою змінної), крок `google-github-actions/auth`, inputs за рішенням 7 (без `infisical-*`, обов'язковий `env-secret`), коментар-приклад у шапці на `@v2`. Перевірка: `make lint test` зелений, `grep -i infisical .github/workflows/deploy.yml` порожній

## 3. `bostud/deploys`: `server.yml` і `build-push.yml`

- [x] 3.1 Написати тести, що падають: крок читання налаштувань `server.yml` пише `traefik.env` з `traefik-env` і завершується помилкою, що називає `ACME_EMAIL`/`DASHBOARD_AUTH`, якщо їх немає; доступ до сервера — той самий контракт, що в 2.1. Перевести `server.yml` на WIF і Secret Manager. Перевірка: тести зелені
- [x] 3.2 Написати тести, що падають: у `build-push.yml` з `env-secret` значення `${VAR}` у `build-args` підставляються з секрету, без `env-secret` автентифікація й читання не виконуються. Перевести `build-push.yml` (рішення 7). Перевірка: тести зелені
- [x] 3.3 Додати в `tests/lint.sh` перевірки: жоден workflow не містить `Infisical`, усі три мають `GCP_WORKLOAD_IDENTITY_PROVIDER` і `GCP_PROJECT_ID`. Оновити `templates/app/deploy.yml` на `@v2` і `env-secret`. Перевірка: `make lint` зелений

## 4. `bostud/deploys`: документація

- [x] 4.1 Замінити `docs/infisical.md` документом `docs/secrets.md` про Secret Manager (назви секретів, мітки, IAM за first-deploy.md §4.4–4.5 zapys, оновлення версій, різниця `v1`/`v2`), оновити посилання в `README.md`, `docs/new-app.md`, `docs/rollout.md`, `docs/server-setup.md`. Перевірка: `grep -ri infisical docs README.md` лишає лише згадки про `v1`; коміт у `main` локально, без тегу й push

## 5. zapys: перехід на `@v2`

- [x] 5.1 Додати в `deploy/test/lint.sh` перевірку, що падає: `.github/workflows/deploy.yml` викликає `bostud/deploys/.github/workflows/deploy.yml@v2`, передає `env-secret: zapys-env` і не містить `infisical-`. Змінити `.github/workflows/deploy.yml` (і коментар `health-url`: `APP_DOMAIN` із `zapys-env`). Перевірка: `make lint-deploy` зелений (actionlint резолвить `@v2` лише після push тегу; до того перевірка контракту — власна)
- [x] 5.2 Прибрати Infisical з коментарів `deploy/compose.yaml`, `deploy/remote/deploy.sh`, `.github/workflows/deploy-manual.yml`, `.env.example`, `deploy/test/deploy_test.sh` і банери «Цільова схема» з `docs/first-deploy.md` та `docs/deployment.md`; у first-deploy.md §0 і §5 прибрати «зміна ще не на GitHub». Перевірка: `grep -rni infisical --exclude-dir=archive --exclude-dir=graphify-out .` дає лише згадки в first-deploy.md про прибирання старого проєкту Infisical; `make lint-deploy test-deploy` зелені
- [x] 5.3 Написати `docs/adr/0005-deploy-secrets-in-gcp-secret-manager.md` (рішення 10) і додати його в список ADR у `CLAUDE.md`. Перевірка: файл має `status: accepted`, розділ «Considered Options», посилання з `CLAUDE.md` відкривається
- [x] 5.4 `openspec validate migrate-secrets-to-gcp-secret-manager --strict` без помилок; `graphify update .`. Перевірка: обидві команди завершуються з кодом 0

## Workflow follow-up

- Ручні кроки за `docs/first-deploy.md` §1–4: SSH-ключ CI, DNS, VPS, Google Cloud project, OAuth client, WIF, сім секретів і IAM-прив'язки (§4.6 перевірка).
- `bostud/deploys` §5: вписати `GCP_*`, тег `v2`, push `main` і тегу (запуститься `server`), зробити репозиторій публічним, перевірити Traefik.
- zapys: environment `production` (гілки `develop`, `main`), push гілки, PR у `develop`, заархівувати цю зміну до злиття, злити після зеленого CI.
- **deploy-manual** з `develop` (§8), перевірка §9; у лозі кроку auth звірити `sub` з IAM-прив'язкою `zapys-env`.
- Після першого успішного деплою видалити старі `VPS_SSH_*`/`APP_DOMAIN` у GitHub і проєкт `zapys` в Infisical.
