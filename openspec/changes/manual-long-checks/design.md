# Design

## Context

Мотивацію й заміри наведено в proposal.md. Поточний стан:

- `ci.yml` має jobs `api`, `web`, `images` (matrix api/web), `deploy` (`make lint-deploy` + `make test-deploy`) і `e2e` (`needs: [api, web]`). Він запускається на `pull_request` і через `workflow_call` з `deploy-manual.yml`.
- `deploy-manual.yml`: `guard` → `ci` → `publish` (`bostud/deploys` `build-push.yml@v2`, `skip-if-exists`) → `deploy` (`deploy.yml` → `validate`, `deploy`, `smoke`).
- `concurrency` у workflows zapys немає. Черга розгортань (`deploy-zapys`) живе в `bostud/deploys` і цією зміною не зачіпається.
- Тест `allowed-ref.sh` зараз лежить у `deploy/test/deploy_test.sh`, тобто в довгому наборі.
- Кеш образів: CI пише `scope=api|web`, `publish` пише `scope=zapys-api|zapys-web`. GitHub дозволяє PR читати кеш базової гілки, але не навпаки.

## Goals / Non-Goals

**Goals:**

- Швидкий автоматичний gate на PR, який запускає лише jobs змінених частин.
- Довгі набори запускаються вручну з будь-якої гілки, а в `deploy-manual` за прапорцем.
- Без сторонніх actions для визначення змін.

**Non-Goals:**

- Пришвидшення самих наборів (`make test-deploy`, e2e, `go test -race`).
- Пропуск CI в `deploy-manual` для коміту, що вже пройшов CI в PR. SHA merge-коміту відрізняється від перевіреного, а звірка за деревом ускладнює workflow заради ~2 хв.
- Зміни в `bostud/deploys`.

## Decisions

### D1. Потоки після зміни

```mermaid
flowchart LR
  subgraph PR["pull_request → ci.yml"]
    CH[changes] -->|api| API[api]
    CH -->|web| WEB[web]
    CH -->|api| IA[image api]
    CH -->|web| IW[image web]
    CH -->|deploy| DL["deploy (lint, ci scripts)"]
  end
  subgraph LONG["workflow_dispatch → checks-long.yml"]
    E2E[e2e]
    DT[deploy script test]
  end
  subgraph DM["workflow_dispatch → deploy-manual.yml"]
    G[guard] --> C["ci (all fast, no images)"]
    G -. long_checks .-> L[checks-long]
    C --> P[publish]
    L -. success or skipped .-> P
    P --> D[deploy → smoke]
  end
```

### D2. Визначення змінених частин: власний скрипт `deploy/ci/changed-areas.sh`

1. Job `changes` виконується завжди. На `pull_request` він робить checkout з `fetch-depth: 0` (репозиторій малий, історія займає секунди) і запускає скрипт.
2. Скрипт отримує `git diff --name-only "$BASE_SHA...$HEAD_SHA"` і пише в `$GITHUB_OUTPUT` `api=`, `web=`, `deploy=` (`true`/`false`):
   - `apps/api/**` → `api`;
   - `apps/web/**` → `web`;
   - `deploy/**`, `Makefile` → `deploy`;
   - `.github/**` → усі три;
   - решта (`docs/`, `openspec/`, `*.md`, `graphify-out/`) → нічого.
3. Без PR-контексту (`workflow_call` з `deploy-manual`) `changes` без checkout пише всі три `true`. Jobs мають просту умову `needs: changes` + `if: needs.changes.outputs.<area> == 'true'`. Якби `changes` пропускався поза PR, залежні jobs теж пропускалися б: типове `success()` не пускає далі після пропущеного предка.
4. `changes` має бути обов'язковою перевіркою. Якщо він впаде, залежні jobs пропустяться, а пропущений job GitHub вважає успішним.

Розглянуті альтернативи:

- `on.pull_request.paths`: пропускає весь workflow, і обов'язкові перевірки висять у стані «Expected» назавжди.
- `dorny/paths-filter`: стороння залежність заради 20 рядків bash, які ще й легше протестувати.

Пропущений через `if` job GitHub вважає успішним для обов'язкових перевірок, тож PR лише з документацією зливається.

### D3. Образи: два jobs замість matrix

1. `image-api` і `image-web` замість `images` (matrix). Умова `if` на рівні job не бачить `matrix`, тож пропустити один варіант matrix можна лише кроками, а тоді job однаково займає runner.
2. `scope=zapys-api` / `zapys-web` такі самі, як у `build-push.yml`. PR читає кеш, який `publish` записав на `develop`.
3. Вхід `ci.yml` `images` (boolean, типово `true`). `deploy-manual` передає `false`: публікація однаково збирає ті самі образи, і якщо збирання впаде, нічого не буде запушено.

### D4. `checks-long.yml`

1. Тригери: `workflow_dispatch` (входи `e2e`, `deploy_script`, обидва типово `true`) і `workflow_call` з тими самими входами.
2. Jobs `e2e` (переноситься з `ci.yml` без змін) і `deploy-script` (`make test-deploy`), кожен з `if` на свій вхід.
3. Оператор запускає його з гілки PR: Actions → checks-long → Run workflow → гілка. Посилання на запуск додається в PR, якщо зміна торкається e2e-шляхів або `deploy/`. Як нагадування це записано в `docs/development.md`, а не в автоматичному правилі.

Розглянута альтернатива: запуск за міткою PR (`pull_request: types: [labeled]`). Результат був би видно на PR, але це ще одна подія й ще одна умова. Відкладено.

### D5. `deploy-manual.yml`

1. Вхід `long_checks` (boolean, типово `false`).
2. `ci` з `images: false`.
3. `long` використовує `checks-long.yml` з `if: inputs.long_checks` і `needs: guard`, паралельно з `ci`.
4. `publish` має `needs: [guard, ci, long]` і `if: ${{ !failure() && !cancelled() }}`. Пропущений `long` не блокує публікацію, а впалий блокує.
5. `deploy` має `needs: [guard, publish]` і ту саму умову. Типове `success()` перевіряє і пропущених предків, тож без умови `deploy` пропустився б разом з `long`.

### D6. `concurrency` для PR

```yaml
concurrency:
  group: ci-${{ github.event_name == 'pull_request' && github.ref || github.run_id }}
  cancel-in-progress: true
```

1. Для PR група дорівнює `refs/pull/N/merge`, тож новий коміт скасовує старий запуск.
2. Під `workflow_call` група унікальна (`run_id`), тож `deploy-manual` нічого не скасовує.

### D7. Тести CI-скриптів у швидкому gate

1. Новий `deploy/test/ci_test.sh` (лише bash і git, без Docker) запускається через `make test-ci`:
   - `changed-areas.sh` на тимчасовому git-репозиторії з комітами в різних шляхах;
   - тест `allowed-ref.sh`, перенесений з `deploy_test.sh`.
2. Job `deploy (lint, ci scripts)` запускає `make lint-deploy` і `make test-ci`.
3. `deploy/test/lint.sh` перевіряє контракт: у `ci.yml` немає `make test-deploy` і `make test-e2e`, `checks-long.yml` їх має, `ci.yml` має `concurrency` з `cancel-in-progress`, `deploy-manual.yml` має вхід `long_checks`.

## Risks / Trade-offs

- [PR зливається без e2e і тесту `deploy.sh`] → smoke-тести після кожного розгортання, `long_checks` у `deploy-manual`, нагадування в `docs/development.md`; відкат без перезбирання вже є.
- [Зміна в `apps/api` ламає веб-тести] → веб-тести мокують API через MSW, тож від коду API не залежать. Контракт перевіряє e2e, який запускається вручну.
- [Неправильне правило в `changed-areas.sh` пропускає потрібну перевірку] → скрипт має власні тести, а зміна `.github/**` запускає все. `deploy-manual` завжди запускає всі швидкі перевірки.
- [Нові назви обов'язкових перевірок] → крок міграції нижче; поки його не зроблено, PR блокується, а не зливається без перевірок.

## Migration Plan

1. Злити зміну в `develop` через PR. У цьому PR змінюється `.github/**`, тож запускаються всі нові jobs, і їхні назви з'являються в налаштуваннях.
2. Settings → Rules для `develop` і `main`: обов'язкові `changes`, `api (lint, unit, integration, archtest)`, `web (lint, typecheck, unit, build)`, `image (api)`, `image (web)`, `deploy (lint, ci scripts)`. Прибрати `images (build only) (api|web)`, `deploy (lint, script test)`, `e2e (go-api-tester + Playwright)`.
3. Перший `deploy-manual` після злиття запустити з `long_checks: true`, щоб перевірити новий шлях.
4. Відкат: revert PR і повернути старий список обов'язкових перевірок.
