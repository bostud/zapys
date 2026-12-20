# Design

## Context

- zapys не тримає логіки розгортання: `.github/workflows/deploy.yml` лише викликає reusable workflow `bostud/deploys/.github/workflows/deploy.yml@v1`, а `deploy-manual.yml` так само кличе `build-push.yml@v1`. Уся робота з секретами живе в `bostud/deploys` (окремий репозиторій без OpenSpec, тож його зміна описана тут як реалізація контракту zapys).
- `deploys@v1` читає секрети кроком `Infisical/secrets-action`: `vps-infra:/deploy` експортується у змінні оточення job-а, `.env` застосунку пишеться у файл `KEY='value'`, який workflow потім читає як shell (health URL) і копіює на сервер.
- Reusable workflow виконується в контексті викликача: `actions/checkout` бере репозиторій zapys, а не `bostud/deploys`. Тому логіка має лишатися вбудованою в `run:` кроків, а не в окремих скриптах `bostud/deploys`.
- Контракт уже зафіксовано в документації: [first-deploy.md](../../../docs/first-deploy.md) §4–5 (назви секретів, мітки, IAM-прив'язки, `GCP_WORKLOAD_IDENTITY_PROVIDER`, `GCP_PROJECT_ID`, `env-secret`) і [deployment.md](../../../docs/deployment.md).
- На ubuntu-latest `gcloud` встановлено, `google-github-actions/auth` з WIF без сервісного акаунта налаштовує його через файл облікових даних.

## Goals / Non-Goals

**Goals:**
- `deploys@v2` з тим самим набором кроків, що й `v1`, але з Secret Manager як єдиним джерелом секретів.
- Поведінка з помилками, яку можна перевірити тестом без справжнього Google Cloud: відсутній секрет зупиняє workflow до SSH і називає секрет.
- zapys переходить на `@v2` однією зміною workflow.

**Non-Goals:**
- Переведення інших застосунків (eventhub тощо) з `v1`; `v1` не змінюється.
- Автоматизація створення Google Cloud project, WIF і секретів (ручні кроки first-deploy.md §4 лишаються ручними).
- Ротація паролів бази й Redis.
- Будь-які зміни в API чи web.

## Decisions

### 1. Прямий WIF без сервісного акаунта, `gcloud` замість окремої action
Workflows викликають `google-github-actions/auth` з `workload_identity_provider` і `project_id`, а секрети читають `gcloud secrets versions access latest --secret=<name> --project=<GCP_PROJECT_ID>`.
- *Чому:* доступ видається ідентичностям пулу на рівні окремого секрету (first-deploy.md §4.5), сервісний акаунт і його ключі не потрібні. `gcloud` уже є на runner-і, тож не треба тягнути ще одну сторонню action з доступом до секретів.
- *Альтернативи:* `google-github-actions/get-secretmanager-secrets` — зручно для змінних, але кладе значення у outputs кроку, що ускладнює запис багаторядкового ключа у файл і контроль маскування; REST через `curl` із федеративним токеном — більше коду без виграшу; сервісний акаунт з impersonation — зайва сутність для однієї ролі.
- Версії: мажорна версія `google-github-actions/auth`, актуальна на момент реалізації, закріплена так само, як інші actions у `deploys`.

### 2. Значення ідентифікаторів у workflows, а не в секретах
`GCP_WORKLOAD_IDENTITY_PROVIDER` і `GCP_PROJECT_ID` — рядки в `env:` кожного з трьох workflows, порожні в репозиторії до кроку first-deploy.md §5.1. Перший крок job-а падає з помилкою, якщо вони порожні.
- *Чому:* так само, як `INFISICAL_IDENTITY_ID` у `v1`: значення не секретні (без токена з потрібними claims нічого не дають), а викликачам не треба нічого передавати.

### 3. Читання секретів одним кроком із перевіркою всіх відразу
Крок «Server access» читає `vps-ssh-host`, `vps-ssh-user`, `vps-ssh-key`, `vps-ssh-known-hosts`, `ghcr-read-token` і одразу розкладає їх у файли під `$RUNNER_TEMP` / `~/.ssh` з правами `600`; у змінні оточення наступних кроків секретні значення не потрапляють. Якщо будь-який секрет не прочитався або порожній, крок збирає всі такі назви й завершується `::error::not readable in Secret Manager <project>: <names>` до першого `ssh`.
- *Чому:* сценарії «Відсутній секрет доступу» і «Відбиток не задано» з delta-spec; повний список відсутніх економить ітерації під час першого налаштування.
- *Чому файли, а не `$GITHUB_ENV`:* багаторядковий ключ, і менше місць, де значення може потрапити в лог.

### 4. `vps-ssh-known-hosts` і `ghcr-read-token` обов'язкові
Secret Manager з доступом на рівні окремого секрету відповідає `PERMISSION_DENIED (or it may not exist)` і для відсутнього, і для забороненого секрету. Необов'язковий секрет означав би, що помилка IAM мовчки вмикає `ssh-keyscan` (довіру до першого ключа) або пропускає вхід у GHCR. Тому обидва обов'язкові, гілку з `ssh-keyscan` прибрано.
- *Альтернатива:* input `ghcr-login: false` для застосунків із публічними образами — відкладено, доки такий застосунок не з'явиться.

### 5. Маскування
Перед будь-яким використанням крок робить `::add-mask::` для кожного непорожнього рядка `vps-ssh-key` і для `ghcr-read-token`. `.env` застосунку не маскується поштучно: він лише пишеться у файл і копіюється `scp`, його вміст не виводиться. Маскувати весь `.env` не можна: `APP_DOMAIN` тоді став би `***`, і GitHub відкинув би output `origin`, яким користуються smoke-тести.
- *Компроміс:* захист `.env` тримається на тому, що жоден крок його не друкує; тест перевіряє, що кроки не виводять вміст файлу.

### 6. `.env` застосунку — один секрет у форматі `KEY='value'`
Input `env-secret` називає секрет; workflow записує його останню версію у `$RUNNER_TEMP/app.env` (`600`) і, як і в `v1`, читає як shell лише для підстановки в `health-url`. Формат `KEY='value'` без `export` закріплено в документації (first-deploy.md §4.4); якщо `. app.env` падає, крок завершується з помилкою, яка називає секрет, але не друкує вміст.
- *Альтернатива:* окремий секрет на кожну змінну — дорожче (оплата за активні версії), складніше в IAM і не дає `.env.prev` одним файлом.

### 7. Inputs `v2`
- `deploy.yml`: прибрати `infisical-project`, `infisical-env`, `infisical-path`; додати обов'язковий `env-secret`. Решта inputs і output `origin` без змін.
- `build-push.yml`: `infisical-project` / `infisical-env` → необов'язковий `env-secret`; якщо він заданий, workflow автентифікується (викликачу потрібен `id-token: write`) і підставляє `${VAR}` у `build-args`, як раніше.
- `server.yml`: читає `vps-ssh-*`, `ghcr-read-token` і `traefik-env` (перевіряє наявність `ACME_EMAIL`, `DASHBOARD_AUTH`).

### 8. Тести в `bostud/deploys` на вбудованих кроках
Новий `tests/secrets_test.sh` дістає `run:` потрібних кроків із workflow-файлів (`yq` у Docker, як `actionlint` і `shellcheck` у `tests/lint.sh`) і виконує їх із підставними `gcloud`, `ssh`, `scp` у `PATH`, які записують виклики. Так тестується саме той код, що піде в workflow, без копії логіки. `make test` запускає його разом з наявними тестами; `tests/lint.sh` додатково перевіряє, що в workflows не лишилось `Infisical` і що `GCP_*` присутні в усіх трьох.

### 9. Перевірка в zapys
`deploy/test/lint.sh` (`make lint-deploy`, уже в CI) отримує перевірку контракту виклику: `.github/workflows/deploy.yml` використовує `bostud/deploys/.github/workflows/deploy.yml@v2`, передає `env-secret: zapys-env` і не містить `infisical-`. Це падаючий тест, з якого починається зміна в zapys.

### 10. ADR
`docs/adr/0005-deploy-secrets-in-gcp-secret-manager.md`: сховище секретів розгортання — Google Secret Manager через WIF; розглянуті Infisical (поточний `v1`) і GitHub Actions secrets (секрети в кожному репозиторії, дублювання доступу до сервера).

## Risks / Trade-offs

- [`sub` токена має інший формат, ніж у IAM-прив'язці `zapys-env`] → перший деплой одразу покаже помилку з назвою `zapys-env`; у first-deploy.md §10 є діагностика; формат `repo:bostud@<owner_id>/zapys@<repo_id>:environment:production` перевірити на першому запуску в лозі кроку auth.
- [Push у `main` `bostud/deploys` запускає `server.yml`, який уже читає Secret Manager] → секрети `vps-ssh-*`, `ghcr-read-token`, `traefik-env` і IAM мають бути створені до push (порядок first-deploy.md: §4 перед §5.2); інакше `server` падає до SSH і нічого не змінює на сервері, повторюється вручну.
- [Інші застосунки на `v1` з порожнім `INFISICAL_IDENTITY_ID`] → поза цією зміною; `v1` лишається незмінним, їхній стан не погіршується.
- [Тег `v2` переміщується (`git tag -f`) під час налаштування] → лише до першого успішного деплою; після нього `v2` не переписується, виправлення йдуть новими комітами з переміщенням тегу лише за явним рішенням.
- [Вміст `.env` не замасковано] → жоден крок не друкує файл; тест це перевіряє (рішення 5).

## Migration Plan

1. `bostud/deploys`: реалізувати `v2` у `main` з порожніми `GCP_*`, тести зелені, без тегу й без push.
2. zapys: гілка зі зміною workflow на `@v2`, лінт зелений, PR у `develop` (не зливати до кроку 5).
3. Google Cloud за first-deploy.md §4: project, OAuth client, WIF, секрети, IAM.
4. `bostud/deploys` §5: вписати `GCP_*`, тег `v2`, push (запускається `server`, ставить Traefik), репозиторій публічний.
5. zapys: заархівувати цю зміну, злити PR у `develop`, environment `production`, **deploy-manual** з `develop`.

**Відкат:** до злиття в zapys нічого не змінюється. Після — повернути `.github/workflows/deploy.yml` на `@v1` неможливо без робочого Infisical, тож відкат означає виправлення секретів/IAM і повторний запуск; на сервері невдалий запуск нічого не змінює, бо секрети читаються до SSH.
