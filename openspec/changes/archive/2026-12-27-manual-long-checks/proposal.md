# Proposal

## Why

Кожен pull request чекає на CI близько 7 хвилин, а `deploy-manual` майже 10 хвилин до самого розгортання. Майже весь цей час займають два довгі набори: `make test-deploy` (6,5–7 хв, job `deploy (lint, script test)`) і e2e (3–4 хв, `go-api-tester` + Playwright, стартує лише після `api` і `web`). Решта перевірок закінчується за 1–2,5 хв. CI також запускає всі jobs на кожен PR, навіть якщо змінено лише `docs/` чи `openspec/`. Крім того, `deploy-manual` повторює весь CI і збирає образи двічі (`images (build only)`, потім `publish`), а кеш Docker-шарів у CI і в `publish` лежить під різними назвами, тож вони не допомагають одне одному.

Акаунт GitHub безкоштовний. Поки репозиторій публічний, хвилини стандартних runner-ів не рахуються, але приватний мав би 2000 хв на місяць, а один PR зараз коштує близько 19 оплачуваних хвилин (кожен job округлюється вгору до хвилини).

Дані з запусків `ci` 50681028071 і `deploy-manual` 50681656144 від 2026-12-20:

| Job | Тривалість |
|---|---|
| `deploy (lint, script test)` | 409–428 с, з них `make test-deploy` 398–413 с |
| `e2e (go-api-tester + Playwright)` | 189–223 с |
| `api (lint, unit, integration, archtest)` | 101–150 с |
| `images (build only)` api / web | 68–89 с / 89–108 с |
| `web (lint, typecheck, unit, build)` | 59–83 с |
| `publish` api / web | 85 с / 66 с |

## What Changes

- Автоматичний CI на pull request запускає лише швидкі перевірки: `api`, `web`, збирання образів і лінт файлів розгортання з тестами CI-скриптів. `make test-deploy` і e2e з нього виходять.
- На pull request запускаються лише перевірки тих частин, які він змінює: `apps/api/**` → API і образ API, `apps/web/**` → вебзастосунок і його образ, `deploy/**` і `Makefile` → лінт розгортання. Зміна `.github/**` запускає все. PR лише з документацією не запускає жодної перевірки, крім визначення змінених частин.
- Новий ручний workflow `checks-long` (Actions → Run workflow, будь-яка гілка) запускає довгі набори: e2e (HTTP і браузерний) і тест серверного `deploy.sh`. Оператор вибирає, які саме.
- Новий коміт у pull request скасовує CI, що ще виконується для попереднього коміту.
- `deploy-manual` запускає повний швидкий gate без окремого збирання образів, бо `publish` збирає ті самі образи. Довгі набори запускаються перед публікацією лише тоді, коли оператор увімкнув вхід `long_checks`. HTTP smoke-тести після розгортання лишаються обов'язковими.
- Кеш Docker-шарів у CI має ті самі назви, що й у `publish` (`zapys-api`, `zapys-web`), тож PR використовує шари, які зібрав `deploy-manual` на `develop`.
- **BREAKING** (налаштування GitHub): змінюється список обов'язкових перевірок гілок `develop` і `main`: `deploy (lint, script test)` і `e2e (go-api-tester + Playwright)` прибираються, а нові назви jobs додаються. Без зміни branch protection злиття заблокується назавжди.

Очікуваний ефект:

| Запуск | Зараз | Після |
|---|---|---|
| PR, змінено API і веб | ~7 хв, ~19 оплачуваних хв | ~2,5 хв, ~9 хв |
| PR лише з веб-змінами | ~7 хв, ~19 хв | ~2 хв, ~4 хв |
| PR лише з документацією | ~7 хв, ~19 хв | <1 хв, ~1 хв |
| `deploy-manual` | ~12 хв | ~5–6 хв |

## Capabilities

### New Capabilities

Немає.

### Modified Capabilities

- `delivery-pipeline`:
  - «Перевірки на кожен pull request» запускає лише перевірки змінених частин;
  - нова вимога: ручний запуск довгих перевірок;
  - нова вимога: новий коміт скасовує попередній запуск CI;
  - «Ручне розгортання з develop або main»: обов'язковий лише швидкий gate, довгі набори вмикає оператор.

## Impact

- Workflows:
  - `.github/workflows/ci.yml`: job визначення змінених частин, умови jobs, окремі jobs образів замість matrix, `concurrency`, вхід для пропуску образів, назви кешу;
  - новий `.github/workflows/checks-long.yml`;
  - `.github/workflows/deploy-manual.yml`: вхід `long_checks`, умови запуску `publish` і `deploy`.
- Скрипти й тести:
  - новий `deploy/ci/changed-areas.sh`;
  - новий швидкий `deploy/test/ci_test.sh`: тести `changed-areas.sh` і `allowed-ref.sh`, бо `make test-deploy` більше не запускається автоматично;
  - `deploy/test/lint.sh`: контракт розподілу jobs.
- Документація:
  - `docs/deployment.md`: обов'язкові перевірки, кроки `deploy-manual`, хто запускає `make test-deploy`;
  - `docs/development.md`: коли запускати `checks-long`;
  - `docs/first-deploy.md` §8: таблиця jobs.
- Налаштування GitHub: оновити список обов'язкових перевірок для `develop` і `main`.
- Код застосунку, `bostud/deploys` і сервер не змінюються.
