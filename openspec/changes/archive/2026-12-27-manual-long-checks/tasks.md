# Tasks

## 1. Визначення змінених частин і тести CI-скриптів

- [x] 1.1 Написати `deploy/test/ci_test.sh` і ціль `make test-ci`. Тести `changed-areas.sh` на тимчасовому git-репозиторії: лише `apps/web` → `web=true`, решта `false`; лише `apps/api` → `api=true`; `deploy/` або `Makefile` → `deploy=true`; лише `docs/`/`openspec/` → усе `false`; `.github/` → усе `true`; зміни в кількох частинах. Перенести тест `allowed-ref.sh` з `deploy/test/deploy_test.sh`. Перевірка: `make test-ci` червоний, бо скрипта ще немає.
- [x] 1.2 Реалізувати `deploy/ci/changed-areas.sh <base> <head>`, який пише `api=`, `web=`, `deploy=` у `$GITHUB_OUTPUT` (або stdout без нього). Перевірка: `make test-ci` зелений, shellcheck через `make lint-deploy` чистий.

## 2. Контракт workflows

- [x] 2.1 Додати в `deploy/test/lint.sh` перевірки (D7): у `ci.yml` немає `make test-deploy` і `make test-e2e`; `ci.yml` має `concurrency` з `cancel-in-progress: true`, job `changes`, jobs `image-api`/`image-web` зі `scope=zapys-api`/`zapys-web`; `checks-long.yml` запускає `make test-deploy` і `make test-e2e`; `deploy-manual.yml` має вхід `long_checks` і передає `images: false`. Перевірка: `make lint-deploy` червоний з поточними workflows.

## 3. Workflows

- [x] 3.1 `ci.yml`: job `changes` (лише `pull_request`), умови jobs за D2, `image-api` і `image-web` замість matrix, вхід `images`, `concurrency` за D6. Job `deploy (lint, ci scripts)` запускає `make lint-deploy` і `make test-ci`. Прибрати `make test-deploy` і `e2e`. Перевірка: перевірки `ci.yml` з 2.1 зелені, actionlint чистий.
- [x] 3.2 Створити `checks-long.yml` за D4 (`workflow_dispatch` і `workflow_call`, входи `e2e` і `deploy_script`). Перевірка: перевірки `checks-long.yml` з 2.1 зелені, actionlint чистий.
- [x] 3.3 `deploy-manual.yml` за D5: вхід `long_checks`, `ci` з `images: false`, job `long`, умови `publish` і `deploy`, коментар у шапці. Перевірка: `make lint-deploy` повністю зелений.

## 4. Документація

- [x] 4.1 `docs/deployment.md`: новий список обов'язкових перевірок (Migration Plan п. 2), кроки й діаграма `deploy-manual` з `long_checks`, абзац «Обидві цілі виконує job…» → `make test-deploy` запускається в `checks-long`. Перевірка: у `docs/` не лишилося назв `deploy (lint, script test)` і `images (build only)`, `grep -rn` порожній.
- [x] 4.2 `docs/development.md`: розділ про `checks-long` (коли запускати: зміни в e2e-шляхах, `deploy/`, auth, PWA; як додати посилання на запуск у PR) і `make test-ci` у таблиці команд. `docs/first-deploy.md` §8: таблиця jobs з новими назвами й порадою запускати перший деплой з `long_checks`. Перевірка: команди з документів збігаються з цілями `Makefile` (`make help`).

## 5. Перевірка

- [x] 5.1 Запустити `make test-ci` і `make lint-deploy`, потім `openspec validate manual-long-checks --strict`. Усе зелене.

## Workflow follow-up

- Злити PR і подивитися, що на ньому запустилися всі нові jobs (змінено `.github/**`).
- Оновити обов'язкові перевірки для `develop` і `main` (design.md, Migration Plan п. 2).
- Запустити `checks-long` вручну з `develop` і перевірити обидва набори.
- Перший `deploy-manual` після злиття запустити з `long_checks: true`.
- Архівувати зміну (`openspec archive manual-long-checks`).
