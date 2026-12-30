# Перше розгортання zapys: Google Cloud, VPS, deploys

Покрокова інструкція від порожнього Google Cloud project до першого релізу zapys на VPS. Кроки йдуть по черзі, кожен спирається на попередні. Регулярні релізи, відкат, бекапи й діагностика описані в [deployment.md](deployment.md).

Секрети читає `bostud/deploys@v2` з **Google Secret Manager** (`google-github-actions/auth` + `gcloud secrets versions access`); zapys викликає його з `env-secret: zapys-env` ([ADR-0005](adr/0005-deploy-secrets-in-gcp-secret-manager.md)).

## Схема

```mermaid
flowchart LR
    O[Оператор] -->|Run workflow| GH[GitHub Actions<br/>zapys → bostud/deploys@v2]
    GH -->|OIDC-токен| STS[Google STS<br/>Workload Identity Federation]
    STS -->|федеративний токен| SM[(Secret Manager<br/>vps-ssh-*, ghcr-read-token,<br/>traefik-env, zapys-env)]
    GH -->|SSH deploy@VPS<br/>.env + compose + deploy.sh| VPS[VPS]
    GH -->|push образів| GHCR[(GHCR)]
    VPS -->|pull| GHCR
    subgraph VPS
        T[Traefik] --> W[zapys-web]
        T --> A[zapys-api]
    end
    U[Користувач] -->|https| T
    U -->|Увійти через Google| G[Google OAuth<br/>accounts.google.com]
    G -->|callback з code| A
```

| Інструмент | Що там для zapys |
|---|---|
| **Локальна машина** | SSH-ключ для CI, `gcloud` CLI |
| **DNS** | A/AAAA-запис домену zapys |
| **VPS** | наявний користувач `deploy` з доступом до Docker, Traefik, каталог `/opt/apps/zapys` |
| **Google Cloud** | project з OAuth client для входу через Google, Workload Identity Federation для GitHub OIDC, Secret Manager із доступом до сервера і `.env` застосунку |
| **`bostud/deploys`** | reusable workflows `build-push.yml@v2` і `deploy.yml@v2`, які викликає zapys; workflow `server`, що ставить Traefik |
| **nginx** (лише якщо він тримає 80/443) | тимчасовий міст на Traefik |
| **zapys** (GitHub) | гілки, environment `production`, запуск **deploy-manual** |

Далі в прикладах `zapys.example.com` означає домен zapys, `<IP>` адресу VPS, `<PROJECT_ID>` id Google Cloud project, а `<PROJECT_NUMBER>` його номер.

### Порядок дій

| # | Інструмент | Дія | Потрібно для |
|---|---|---|---|
| 1 | Локальна машина | згенерувати SSH-ключ CI, встановити `gcloud` | 3.2, 4.4 |
| 2 | DNS | A-запис на `<IP>` | 4.2 (redirect URI), 6, 8 |
| 3 | VPS | ключ CI в `authorized_keys`, firewall, bootstrap, з'ясувати порти 80/443 | 4.4 (known_hosts, порти), 5.4 |
| 4 | Google Cloud | project → OAuth client → WIF → секрети → доступ | 5, 8 |
| 5 | `bostud/deploys` | вписати WIF provider, тег `v2`, push, Traefik | 8 |
| 6 | nginx | міст (лише якщо 80/443 зайняті) | 8 |
| 7 | zapys (GitHub) | environment, гілки, злиття | 8 |
| 8 | GitHub Actions | **deploy-manual** | |

## 0. Що підготувати

- [ ] Домен для zapys і доступ до його DNS.
- [ ] VPS: IP, SSH-доступ своїм користувачем із `sudo`, наявний користувач `deploy`.
- [ ] Google-акаунт і billing account у Google Cloud (Secret Manager без billing не вмикається; для zapys витрати в межах безкоштовного ліміту або центів на місяць).
- [ ] Локально: `~/projects/personal/deploys` з `main` на Secret Manager (тег `v2` і push — у §5) і гілка zapys `feature/gcp-secret-manager` з переходом на `@v2`.

## 1. Локальна машина

### 1.1 SSH-ключ для CI

Окремий ключ, яким GitHub Actions заходить на сервер як `deploy`. Особистий ключ для цього не використовувати.

```bash
ssh-keygen -t ed25519 -f ~/.ssh/vps-deploy -N "" -C "github-actions deploy"
```

Приватна частина піде в Secret Manager (§4.4), публічна на сервер (§3.2).

### 1.2 gcloud CLI

```bash
gcloud version || echo "встановити: https://cloud.google.com/sdk/docs/install"
gcloud auth login
```

## 2. DNS

- [ ] A-запис `zapys.example.com` → `<IP>`. Якщо на сервері є IPv6, ще й AAAA.
- [ ] Перевірка: `dig +short zapys.example.com` дає `<IP>`.

## 3. VPS

### 3.1 Користувач `deploy`

Користувач уже є. Перевірити, що він бачить Docker:

```bash
id deploy                                   # серед груп є docker
sudo -u deploy docker ps --format '{{.Names}}' | head -3
docker compose version
```

Якщо `docker` у групах немає: `sudo usermod -aG docker deploy`.

### 3.2 Ключ CI

```bash
sudo install -d -m 700 -o deploy -g deploy /home/deploy/.ssh
echo "<вміст ~/.ssh/vps-deploy.pub>" | sudo tee -a /home/deploy/.ssh/authorized_keys
sudo chown deploy:deploy /home/deploy/.ssh/authorized_keys && sudo chmod 600 /home/deploy/.ssh/authorized_keys
```

Перевірка зі своєї машини тим самим ключем, що піде в Secret Manager:
```bash
ssh -i ~/.ssh/vps-deploy deploy@<IP> 'docker ps --format "{{.Names}}" | head -3'
```

Відбиток ключа хоста, щоб звірити його в §4.4:
```bash
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

### 3.3 Firewall

```bash
sudo ufw allow OpenSSH && sudo ufw allow 80,443/tcp && sudo ufw enable && sudo ufw status
```

### 3.4 Bootstrap і каталог zapys

З локальної копії `deploys`:
```bash
scp ~/projects/personal/deploys/server/bootstrap.sh <you>@<IP>:/tmp/
ssh <you>@<IP> 'sudo bash /tmp/bootstrap.sh deploy && sudo install -d -o deploy -g deploy /opt/apps/zapys'
```
Має вивести `bootstrap: OK`. Скрипт створює `/opt/traefik`, `/opt/deploys/bin`, `/opt/apps` і Docker-мережу `proxy`, а друга команда створює `/opt/apps/zapys`. Повторний запуск нічого не ламає.

### 3.5 Хто тримає 80/443

```bash
sudo ss -tlnp '( sport = :80 or sport = :443 )'
```

- **Порожньо:** Traefik стане на 80/443 сам. `HTTP_PORT`/`HTTPS_PORT` у `traefik-env` (§4.4) не задавати, §6 пропустити.
- **nginx** (зараз так, бо на ньому brands і eventhub): Traefik піде на 8000/8443 (`HTTP_PORT`/`HTTPS_PORT` у `traefik-env`), а nginx пересилатиме домен zapys на Traefik (§6). brands і eventhub лишаються на nginx, поки не настане їхня черга ([`bostud/deploys` docs/rollout.md](https://github.com/bostud/deploys/blob/main/docs/rollout.md)). Перевірити, що 8000/8443 вільні: `sudo ss -tlnp '( sport = :8000 or sport = :8443 )'` нічого не виводить.

## 4. Google Cloud

Один project тримає все: OAuth client для входу, Workload Identity Federation для GitHub Actions і Secret Manager. Команди виконуються на своїй машині.

### 4.1 Project, billing, API

```bash
gcloud projects create <PROJECT_ID> --name="bostud prod"
gcloud billing accounts list                                   # ACCOUNT_ID
gcloud billing projects link <PROJECT_ID> --billing-account=<ACCOUNT_ID>
gcloud config set project <PROJECT_ID>
gcloud services enable secretmanager.googleapis.com iam.googleapis.com \
  iamcredentials.googleapis.com sts.googleapis.com
gcloud projects describe <PROJECT_ID> --format='value(projectNumber)'   # <PROJECT_NUMBER>
```

`<PROJECT_ID>` має бути глобально унікальним. `<PROJECT_NUMBER>` знадобиться в §4.3, §4.5 і §5.1.

### 4.2 Вхід через Google (OAuth client)

Google Cloud Console → project `<PROJECT_ID>` → **Google Auth Platform**:

1. **Branding:** App name `zapys`, User support email, Developer contact email. **Authorized domains:** `example.com` (домен zapys без піддоменів). Логотип не додавати: з ним Google вимагає перевірку бренду.
2. **Audience:** User type **External** → **Publish app**. Поки застосунок у статусі *Testing*, увійти можуть лише додані тестові користувачі. Scopes входу нечутливі, тож перевірка Google для публікації не потрібна.
3. **Data Access → Add or remove scopes:** `openid`, `.../auth/userinfo.email`, `.../auth/userinfo.profile`.
4. **Clients → Create client:** тип **Web application**, назва `zapys-prod`.
   - *Authorized JavaScript origins* не потрібні, бо вхід іде через редирект сервера.
   - *Authorized redirect URIs*: рівно `https://zapys.example.com/api/auth/google/callback`.
5. Скопіювати **Client ID** і **Client secret** одразу: секрет показується лише під час створення. Вони підуть у `zapys-env` (§4.4) і більше ніде не зберігаються, у GitHub вони не потрібні.

Повний опис змінних входу: [deployment.md](deployment.md#вхід-через-google).

### 4.3 Workload Identity Federation для GitHub Actions

GitHub Actions отримує доступ до секретів за OIDC-токеном job-а, без ключів сервісного акаунта. Доступ видається напряму ідентичностям пулу, без service account.

```bash
gcloud iam workload-identity-pools create github \
  --location=global --display-name="GitHub Actions"

gcloud iam workload-identity-pools providers create-oidc github-actions \
  --location=global --workload-identity-pool=github \
  --display-name="bostud/deploys workflows" \
  --issuer-uri=https://token.actions.githubusercontent.com \
  --attribute-mapping='google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.repository_owner_id=assertion.repository_owner_id,attribute.job_workflow_ref=assertion.job_workflow_ref' \
  --attribute-condition="assertion.repository_owner_id == '25035960' && assertion.job_workflow_ref.startsWith('bostud/deploys/.github/workflows/')"
```

- [ ] Скопіювати назву provider-а, вона не є секретом і знадобиться в §5.1:
  ```bash
  gcloud iam workload-identity-pools providers describe github-actions \
    --location=global --workload-identity-pool=github --format='value(name)'
  # projects/<PROJECT_NUMBER>/locations/global/workloadIdentityPools/github/providers/github-actions
  ```

Ось як ці правила зустрічаються з токеном, який GitHub видає job-у деплою zapys. Репозиторій створено після 15.07.2026, тому `sub` містить числові id:

| Claim токена | Значення для zapys | Що перевіряє |
|---|---|---|
| `sub` | `repo:bostud@25035960/zapys@1487626443:environment:production` | `google.subject`; доступ до `zapys-env` (§4.5) |
| `aud` | `https://iam.googleapis.com/projects/<PROJECT_NUMBER>/locations/global/workloadIdentityPools/github/providers/github-actions` | allowed audiences provider-а (типове значення, `google-github-actions/auth` ставить саме його) |
| `repository_owner_id` | `25035960` | attribute condition |
| `job_workflow_ref` | `bostud/deploys/.github/workflows/deploy.yml@refs/tags/v2` | attribute condition |
| `repository` | `bostud/zapys` | `attribute.repository` |

`job_workflow_ref` вказує на workflow із `bostud/deploys`, а не на workflow zapys. Тому токен обмінює лише код, що лежить у `bostud/deploys`, навіть якщо в zapys з'явиться інший workflow. Чужий репозиторій отримає відмову ще на обміні токена, бо його `repository_owner_id` не `25035960`.

### 4.4 Секрети

Secret Manager не має папок: кожен секрет окремий, групи позначено мітками. Значення передаються через stdin або тимчасовий файл, щоб не потрапити в історію shell.

**Доступ до сервера** (замість `vps-infra:/deploy`):

```bash
printf '%s' '<IP>'  | gcloud secrets create vps-ssh-host --data-file=- --labels=scope=vps-infra
printf '%s' deploy  | gcloud secrets create vps-ssh-user --data-file=- --labels=scope=vps-infra
gcloud secrets create vps-ssh-key --data-file="$HOME/.ssh/vps-deploy" --labels=scope=vps-infra
ssh-keyscan -t ed25519 <IP> | tee /dev/stderr | gcloud secrets create vps-ssh-known-hosts --data-file=- --labels=scope=vps-infra
read -rs T && printf '%s' "$T" | gcloud secrets create ghcr-read-token --data-file=- --labels=scope=vps-infra; unset T
```

| Секрет | Значення | Примітка |
|---|---|---|
| `vps-ssh-host` | `<IP>` | |
| `vps-ssh-user` | `deploy` | |
| `vps-ssh-key` | приватний ключ із §1.1 разом із рядками `-----BEGIN/END-----` | |
| `vps-ssh-known-hosts` | рядок `<IP> ssh-ed25519 AAAA…` | відбиток (`ssh-keygen -lf -` на цей рядок) має збігтися з §3.2 |
| `ghcr-read-token` | classic PAT | GitHub → Settings → Developer settings → Tokens (classic), scope лише `read:packages`, без строку дії або з нагадуванням. Потрібен, бо пакети `ghcr.io/bostud/zapys-*` приватні, навіть коли репозиторій публічний |

**Traefik** (замість `vps-infra:/traefik`): один секрет у форматі `.env`, кожне значення в одинарних лапках.

```bash
umask 077; f=$(mktemp)
cat > "$f" <<'EOF'
ACME_EMAIL='you@example.com'
DASHBOARD_AUTH='<вивід htpasswd без змін, разом із $>'
DASHBOARD_HOST='traefik.zapys.example.com'
HTTP_PORT='8000'
HTTPS_PORT='8443'
TRUSTED_PROXY_IPS='<шлюз мережі proxy>/32'
EOF
"${EDITOR:-vi}" "$f"
gcloud secrets create traefik-env --data-file="$f" --labels=scope=vps-infra && shred -u "$f"
```

- `DASHBOARD_AUTH`: `docker run --rm httpd:2-alpine htpasswd -nbB admin '<пароль>'`. Одинарні лапки зберігають `$` буквально.
- `DASHBOARD_HOST` необов'язковий (потрібен свій DNS-запис).
- `HTTP_PORT`, `HTTPS_PORT`, `TRUSTED_PROXY_IPS` **лише якщо 80/443 тримає nginx** (§3.5), інакше рядки видалити.
- `TRUSTED_PROXY_IPS`: з цієї адреси Traefik бачить nginx сервера. Без неї API не знає адрес відвідувачів і не обмежує кількість запитів ([deployment.md](deployment.md#ліміт-запитів)). Дізнатися на сервері:
  ```bash
  docker network inspect proxy --format '{{(index .IPAM.Config 0).Gateway}}/32'   # наприклад 172.18.0.1/32
  ```

**`.env` застосунку** (замість `zapys:prod`): секрет `zapys-env`, вміст `/opt/apps/zapys/.env`. Кожен деплой рендерить його заново. Формат той самий: один `KEY='value'` на рядок, без `export`, бо workflow ще й читає файл як shell (health URL).

```bash
umask 077; f=$(mktemp)
cat > "$f" <<EOF
APP_DOMAIN='zapys.example.com'
API_PUBLIC_URL='https://zapys.example.com'
POSTGRES_USER='zapys'
POSTGRES_DB='zapys'
POSTGRES_PASSWORD='$(openssl rand -hex 32)'
REDIS_PASSWORD='$(openssl rand -hex 32)'
API_OIDC_ISSUER_URL='https://accounts.google.com'
API_OIDC_CLIENT_ID='<Client ID з §4.2>'
API_OIDC_CLIENT_SECRET='<Client secret з §4.2>'
API_LOG_LEVEL='info'
EOF
"${EDITOR:-vi}" "$f"          # вписати Client ID і secret
gcloud secrets create zapys-env --data-file="$f" --labels=app=zapys && shred -u "$f"
```

| Ключ | Значення |
|---|---|
| `APP_DOMAIN` | `zapys.example.com`, без схеми |
| `API_PUBLIC_URL` | `https://zapys.example.com`, без кінцевого `/`; разом із `/api/auth/google/callback` дає redirect URI з §4.2 |
| `POSTGRES_USER`, `POSTGRES_DB` | `zapys` |
| `POSTGRES_PASSWORD`, `REDIS_PASSWORD` | `openssl rand -hex 32` |
| `API_OIDC_ISSUER_URL` | `https://accounts.google.com` |
| `API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET` | з §4.2. Без них API не стартує |
| `API_LOG_LEVEL` | `info` |

Необов'язкові: `API_SESSION_TTL` (типово `720h`), `BACKUP_KEEP` (типово `3`), `API_STATS_CACHE_TTL` (типово `1h`), `API_STATS_RATE_LIMIT_PER_MINUTE` (типово `60`), `API_RATE_LIMIT_PER_MINUTE` (типово `600`).

**Не** задавати:
- `API_POSTGRES_URL` і `API_REDIS_URL`: їх збирає `deploy/compose.yaml` з паролів вище;
- `WEB_ENVIRONMENT`: він уже `production` у compose;
- `API_OIDC_BACKCHANNEL_URL`, `ZAPYS_NAME`, `PROXY_NETWORK`.

Паролі hex, бо вони потрапляють в URL підключення. Після першого деплою база вже ініціалізована, і нова версія `POSTGRES_PASSWORD` у `zapys-env` сама пароль у базі не змінить (ротація: `bostud/deploys` docs).

Зміна будь-якого значення пізніше означає нову версію секрету; деплой бере `latest`:
```bash
umask 077; f=$(mktemp)
gcloud secrets versions access latest --secret=zapys-env > "$f" && "${EDITOR:-vi}" "$f"
gcloud secrets versions add zapys-env --data-file="$f" && shred -u "$f"
```
Старі версії після успішного деплою варто знищувати (`gcloud secrets versions destroy <N> --secret=zapys-env`), лишаючи попередню для відкату: оплата йде за кількість активних версій.

### 4.5 Доступ до секретів

```bash
POOL="principalSet://iam.googleapis.com/projects/<PROJECT_NUMBER>/locations/global/workloadIdentityPools/github"
SUBJ="principal://iam.googleapis.com/projects/<PROJECT_NUMBER>/locations/global/workloadIdentityPools/github/subject"

# Доступ до сервера: будь-який деплой із bostud/deploys
for s in vps-ssh-host vps-ssh-user vps-ssh-key vps-ssh-known-hosts ghcr-read-token; do
  gcloud secrets add-iam-policy-binding "$s" --role=roles/secretmanager.secretAccessor --member="$POOL/*"
done

# Traefik: лише workflow server у самому bostud/deploys
gcloud secrets add-iam-policy-binding traefik-env --role=roles/secretmanager.secretAccessor \
  --member="$POOL/attribute.repository/bostud/deploys"

# .env zapys: лише job-и zapys в environment production
gcloud secrets add-iam-policy-binding zapys-env --role=roles/secretmanager.secretAccessor \
  --member="$SUBJ/repo:bostud@25035960/zapys@1487626443:environment:production"
```

Роль видається на кожен секрет окремо, а не на весь project: інші застосунки на тому ж пулі не бачать `.env` zapys. Без цих прив'язок деплой зупиниться на першому читанні секрету з `PERMISSION_DENIED`.

### 4.6 Перевірка

```bash
gcloud secrets list --format='table(name,labels)'                 # 7 секретів
gcloud secrets get-iam-policy zapys-env --format='value(bindings.members)'
gcloud secrets versions access latest --secret=zapys-env | cut -d= -f1   # лише ключі
```

## 5. `bostud/deploys`

### 5.1 WIF provider у workflows

```bash
cd ~/projects/personal/deploys
PROVIDER='projects/<PROJECT_NUMBER>/locations/global/workloadIdentityPools/github/providers/github-actions'
sed -i -e "s|^  GCP_WORKLOAD_IDENTITY_PROVIDER: \"\"|  GCP_WORKLOAD_IDENTITY_PROVIDER: \"$PROVIDER\"|" \
       -e 's|^  GCP_PROJECT_ID: ""|  GCP_PROJECT_ID: "<PROJECT_ID>"|' \
  .github/workflows/{deploy,build-push,server}.yml
grep -nE 'GCP_(WORKLOAD_IDENTITY_PROVIDER|PROJECT_ID):' .github/workflows/*.yml   # шість рядків зі значеннями
git commit -am "Set the Google Cloud workload identity provider" && git tag v2
```

Обидва значення не є секретами: без токена з потрібними claims (§4.3) вони нічого не дають.

### 5.2 Push

```bash
git push origin main && git push -f origin v2
```

Push змінює `server.yml`, тому workflow **server** запуститься сам і поставить Traefik, прочитавши `vps-ssh-*` і `traefik-env`. Він спирається на §3 і §4, тож пушити варто лише після них. Якщо запуск упав, його можна повторити: Actions → server → Re-run. Тег `v1` (Infisical) лишається для застосунків, які ще не перейшли.

### 5.3 Публічний репозиторій

zapys публічний, а публічний репозиторій не може викликати workflows приватного. Тому:
- [ ] github.com/bostud/deploys → Settings → General → Danger Zone → **Change visibility → Public** (якщо ще приватний).
- [ ] `curl -s -o /dev/null -w '%{http_code}\n' https://api.github.com/repos/bostud/deploys` дає `200`.

Секретів у репозиторії немає. Чужий workflow, що викличе `bostud/deploys/...@v2`, отримає відмову від Google STS, бо його `repository_owner_id` не `25035960`.

### 5.4 Traefik на сервері

- [ ] Actions → **server**: останній запуск зелений. Якщо його не було, Run workflow.
- [ ] На сервері:
  ```bash
  cd /opt/traefik && docker compose ps                         # traefik (healthy), socket-proxy (running)
  docker compose logs --tail 50 traefik | grep -i level=error  # порожньо
  docker network inspect proxy --format '{{range .Containers}}{{.Name}} {{end}}'   # є traefik
  ```

## 6. Міст nginx → Traefik (лише якщо 80/443 тримає nginx)

nginx приймає `zapys.example.com` і передає запити Traefik. Traefik отримує власний сертифікат через пересланий HTTP-01 challenge, тому після переходу Traefik на 80/443 міст просто видаляється.

Спершу сертифікат для nginx (nginx-плагін certbot уже встановлений для brands):
```bash
sudo certbot certonly --nginx -d zapys.example.com
```

`/etc/nginx/sites-available/zapys.conf`:
```nginx
# Temporary: until Traefik owns 80/443 (bostud/deploys docs/rollout.md §6).
server {
    listen 80;
    listen [::]:80;
    server_name zapys.example.com;

    # Traefik's own Let's Encrypt challenge.
    location /.well-known/acme-challenge/ {
        proxy_pass http://127.0.0.1:8000;
        proxy_set_header Host $host;
    }
    location / {
        return 301 https://$host$request_uri;
    }
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name zapys.example.com;

    ssl_certificate     /etc/letsencrypt/live/zapys.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/zapys.example.com/privkey.pem;

    client_max_body_size 10m;

    location / {
        proxy_pass https://127.0.0.1:8443;
        proxy_ssl_server_name on;
        proxy_ssl_name $host;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        # The visitor's address for the API's rate limit; replaces a claimed one.
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_read_timeout 60s;
    }
}
```

```bash
sudo ln -s /etc/nginx/sites-available/zapys.conf /etc/nginx/sites-enabled/
sudo nginx -t && sudo systemctl reload nginx
```

На версіях nginx до 1.25 рядок `http2 on;` не підтримується. Тоді його треба прибрати й писати `listen 443 ssl http2;`.

Перевірка до деплою zapys: `curl -sI https://zapys.example.com` дає `404` від Traefik, бо маршруту zapys ще немає. Сертифікат при цьому від certbot.

Після деплою zapys перевірити, що ліміт запитів бачить справжні адреси ([deployment.md](deployment.md#ліміт-запитів)).

Коли Traefik переходить на 80/443 (`bostud/deploys` docs/rollout.md §6), видалити міст і сертифікат, а з `traefik-env` прибрати `HTTP_PORT`, `HTTPS_PORT` і `TRUSTED_PROXY_IPS`:
```bash
sudo rm /etc/nginx/sites-enabled/zapys.conf /etc/nginx/sites-available/zapys.conf
sudo certbot delete --cert-name zapys.example.com
```

## 7. zapys на GitHub

- [ ] Гілка `develop` існує (`git ls-remote --heads origin develop`). Якщо її немає, створити з `main`.
- [ ] Settings → Environments → **New environment** `production` → Deployment branches and tags → **Selected branches**: `develop`, `main`. Назва environment входить у `sub` токена, тож вона має бути саме `production`, інакше `zapys-env` не прочитається (§4.5).
- [ ] Settings → Secrets and variables → Actions: нічого не додавати. Старі `VPS_SSH_*` і змінну `APP_DOMAIN` новий деплой не читає; видалити їх після першого успішного запуску.
- [ ] Гілка з переходом на `@v2`:
  1. push гілки;
  2. PR у `develop`;
  3. перед злиттям заархівувати відповідні OpenSpec-зміни (`openspec archive`), щоб `openspec/specs/` описував те, що буде розгорнуто;
  4. CI зелений, злити.

## 8. Перше розгортання

**Actions → deploy-manual → Run workflow**, *Use workflow from* = `develop`, прапорець **long_checks** увімкнути: перший запуск перевіряє все.

| Job | Що робить | Що бачити |
|---|---|---|
| `guard` | дозволяє лише `develop`/`main` | `deploying from develop` |
| `ci` | швидкі перевірки: API, web, лінт розгортання (образи збирає `publish`) | зелений |
| `long` | `checks-long`: e2e і тест `deploy.sh` (лише з `long_checks`) | зелений, ~7 хв |
| `publish` | збирає `ghcr.io/bostud/zapys-api:<sha>` і `zapys-web:<sha>` | перший раз кілька хвилин |
| `deploy / validate inputs` | SHA і registry | |
| `deploy / deploy zapys → VPS` | вхід у Google Cloud через WIF, читає `vps-ssh-*`, `ghcr-read-token` і `zapys-env`, копіює файли в `/opt/apps/zapys`, запускає `deploy.sh` | у лозі `==> volumes`, `==> pull …`, `==> postgres and redis`, `==> backup database`, `==> migrate`, `==> start release <sha>`, `==> deployed <sha>`; далі health `https://zapys.example.com/api/readyz` = `200` |
| `smoke` | `make test-e2e-http` проти домену | зелений |

Перший деплой теж робить дамп ще порожньої бази. Це нормально.

## 9. Перевірка

Зі своєї машини:
```bash
curl -s https://zapys.example.com/api/readyz              # 200 і JSON з перевірками postgres і redis
curl -sI http://zapys.example.com | head -1               # 301/308 на https
curl -s -o /dev/null -w '%{http_code}\n' https://zapys.example.com/   # 200, web
```

Вхід через Google, у вікні інкогніто:
1. `https://zapys.example.com` → **Увійти через Google**.
2. Google показує екран згоди з назвою `zapys` і доменом `example.com`, без попередження «Google hasn't verified this app».
3. Після вибору акаунта відкривається портал. Сесія переживає перезавантаження сторінки.

На сервері:
```bash
cd /opt/apps/zapys
dc='docker compose --env-file .env --env-file .deploy.env'
$dc ps                       # postgres, redis, api, web: healthy; портів на хості немає
cat .deploy.env              # IMAGE_TAG = повний SHA коміту з GitHub (64 hex, репозиторій на SHA-256)
ls -l .env backups/          # .env -rw-------, один дамп
docker volume ls | grep zapys   # zapys-postgres-data, zapys-redis-data
```

Сертифікат Traefik: `docker compose -f /opt/traefik/compose.yaml logs traefik | grep -i zapys` не повинен містити помилок ACME. Без мосту видавцем сертифіката має бути Let's Encrypt: `curl -vI https://zapys.example.com 2>&1 | grep issuer`.

Якщо раніше вже був налаштований Infisical для zapys, після успішного деплою видалити в ньому проєкт `zapys`, а machine identity `github-actions` і `vps-infra` лишити, поки ними користуються застосунки на `@v1`.

## 10. Якщо не вийшло

| Симптом | Причина | Що робити |
|---|---|---|
| `workflow was not found` / `... is not allowed to be used` у `publish` або `deploy` | `bostud/deploys` приватний або тег `v2` не на GitHub | §5.2–5.3 |
| `GCP_WORKLOAD_IDENTITY_PROVIDER is empty` | provider не вписано або `v2` вказує на старий коміт | §5.1–5.2 |
| `The given credential is rejected by the attribute condition` | токен не від workflow `bostud/deploys` або інший `repository_owner_id` | умова в §4.3; справжній токен покаже [actions-oidc-debugger](https://github.com/github/actions-oidc-debugger) |
| `The audience in ID Token ... does not match the expected audience` | workflow передає власну audience | прибрати `audience` з кроку `google-github-actions/auth` або додати її в allowed audiences provider-а |
| `invalid_target` | помилка в назві provider-а, наприклад id project замість номера | §4.3, у назві має бути `<PROJECT_NUMBER>` |
| `PERMISSION_DENIED: Permission 'secretmanager.versions.access' denied` | немає прив'язки на секрет, або `sub` не збігається (environment не `production`, інший репозиторій) | §4.5, `gcloud secrets get-iam-policy <секрет>`; §7 |
| `Secret Manager API has not been used in project` | API не ввімкнено або project без billing | §4.1 |
| `NOT_FOUND: Secret [...] not found` | назва секрету або `GCP_PROJECT_ID` не збігаються | §4.4, §5.1 |
| `Permission denied (publickey)` | публічний ключ не в `authorized_keys` або `vps-ssh-key` записано неповністю | §3.2; ключ разом із рядками BEGIN/END |
| `Host key verification failed` | `vps-ssh-known-hosts` від іншого хоста | §4.4, нова версія з `ssh-keyscan` |
| `/opt/apps/zapys does not exist` | | §3.4 |
| `unauthorized` / `denied` під час `pull` | `ghcr-read-token` відсутній або без `read:packages` | §4.4 |
| `api` unhealthy, деплой червоний на `start` | у `zapys-env` бракує обов'язкової змінної або значення без лапок | `$dc logs --tail 50 api` назве її; нова версія `zapys-env` (§4.4), запустити ще раз |
| health `404` | Traefik не бачить контейнерів zapys або запит іде не туди | `docker network inspect proxy` (є `zapys-api-1`, `zapys-web-1`?); `dig`; §6 |
| health `502` | міст nginx шле не на той порт або Traefik не працює | §5.4, `HTTPS_PORT='8443'` у `traefik-env` |
| Google: `Error 400: redirect_uri_mismatch` | redirect URI у client-і не збігається з `API_PUBLIC_URL` + `/api/auth/google/callback` | §4.2 п. 4 |
| Google: `Error 403: access_denied`, застосунок «has not completed the Google verification process» | застосунок у статусі *Testing* | §4.2 п. 2, **Publish app** |
| `/sign-in?error=failed` | невірний client secret або redirect URI | `$dc logs api`; §4.2; новий secret у client-і → нова версія `zapys-env` |

Невдалий деплой не чіпає працюючу версію і дані. Виправити причину й запустити **deploy-manual** ще раз.

## Далі

- Релізи, відкат, бекапи, відновлення: [deployment.md](deployment.md).
- Перехід Traefik на 80/443 разом із brands і eventhub: `bostud/deploys` [docs/rollout.md](https://github.com/bostud/deploys/blob/main/docs/rollout.md). Після нього прибрати міст (§6).
