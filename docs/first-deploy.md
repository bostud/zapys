# Перше розгортання zapys: Infisical, VPS, deploys

Покрокова інструкція від порожнього Infisical до першого релізу zapys на VPS. Кроки виконуються по черзі: кожен наступний спирається на попередні. Регулярні релізи, відкат, бекапи й діагностика описані в [deployment.md](deployment.md).

| Частина | Що там для zapys |
|---|---|
| **Infisical** | доступ CI до сервера (`vps-infra`) і `.env` застосунку (`zapys`), machine identity для GitHub OIDC |
| **VPS** | Docker, користувач `deploy`, Traefik, каталог `/opt/apps/zapys` |
| **`bostud/deploys`** | reusable workflows `build-push.yml@v1` і `deploy.yml@v1`, які викликає zapys; workflow `server`, що ставить Traefik |
| **zapys** (GitHub) | гілки, environment `production`, запуск **deploy-manual** |

Далі в прикладах `zapys.example.com` означає домен zapys, а `<IP>` — адресу VPS.

## 0. Що підготувати

- [ ] Домен для zapys і доступ до його DNS.
- [ ] IP VPS і SSH-доступ користувачем із `sudo`.
- [ ] Обліковий запис Infisical Cloud (app.infisical.com).
- [ ] Google Cloud project для OAuth client (вхід у портал, §1.4).
- [ ] Локально: `~/projects/personal/deploys` (`main`, локальні коміти ще не на GitHub) і гілка zapys `feature/traefik-deploy`.

## 1. Infisical

### 1.1 Machine identity `github-actions`

Organization → **Access Control → Machine Identities → Create**:
- Name `github-actions`, Organization role **No Access**: доступ дається лише на рівні проєктів.
- Сторінка identity → **Authentication**: видалити Universal Auth → **Add** → **OIDC Auth**:

| Поле | Значення |
|---|---|
| OIDC Discovery URL | `https://token.actions.githubusercontent.com` |
| Issuer | `https://token.actions.githubusercontent.com` |
| CA Certificate | порожньо |
| Subject | `repo:{bostud,bostud@25035960}/*` |
| Audiences | `https://github.com/bostud` |
| Claims | `repository_owner_id` = `25035960`<br>`job_workflow_ref` = `bostud/deploys/.github/workflows/*` |
| Access Token TTL | `600` |
| Access Token Max TTL | `600` |
| Access Token Max Number of Uses | `0` |
| Access Token Trusted IPs | без змін |

- [ ] Скопіювати **Identity ID** (сторінка identity, вгорі). Він не є секретом і знадобиться в §3.1.

Ось як ці правила зустрічаються з токеном, який GitHub видає job-у деплою zapys. Репозиторій створено після 15.07.2026, тому `sub` містить числові id:

| Claim токена | Значення для zapys | Яке поле перевіряє |
|---|---|---|
| `sub` | `repo:bostud@25035960/zapys@1487626443:environment:production` | Subject |
| `aud` | `https://github.com/bostud` | Audiences |
| `repository_owner_id` | `25035960` | Claims |
| `job_workflow_ref` | `bostud/deploys/.github/workflows/deploy.yml@refs/tags/v1` | Claims |

`job_workflow_ref` вказує на workflow із `bostud/deploys`, а не на workflow zapys. Тому секрети отримує лише код, що лежить у `bostud/deploys`, навіть якщо в zapys з'явиться інший workflow.

### 1.2 Проєкт `vps-infra`: доступ до сервера

**New Project** → назва `vps-infra`. Slug має бути саме `vps-infra`: його перевіряє Settings → Project slug. Середовище `prod` є за замовчуванням.

Шлях `/deploy` (Secrets → `prod` → **Add folder** `deploy`):

| Ключ | Значення | Як отримати |
|---|---|---|
| `VPS_SSH_HOST` | `<IP>` | |
| `VPS_SSH_USER` | `deploy` | |
| `VPS_SSH_KEY` | приватний ключ, весь вміст разом із рядками `-----BEGIN/END-----` | `ssh-keygen -t ed25519 -f ~/.ssh/vps-deploy -N "" -C "github-actions deploy"` на своїй машині, потім `cat ~/.ssh/vps-deploy` |
| `VPS_SSH_KNOWN_HOSTS` | рядок `<IP> ssh-ed25519 AAAA…` | `ssh-keyscan -t ed25519 <IP>`. Відбиток звірити з сервером: `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` |
| `GHCR_READ_TOKEN` | classic PAT | GitHub → Settings → Developer settings → Tokens (classic), scope лише `read:packages`, без строку дії або з нагадуванням. Потрібен, бо пакети `ghcr.io/bostud/zapys-*` приватні, навіть коли репозиторій публічний |

Шлях `/traefik`:

| Ключ | Значення |
|---|---|
| `ACME_EMAIL` | email для листів Let's Encrypt |
| `DASHBOARD_AUTH` | вивід `docker run --rm httpd:2-alpine htpasswd -nbB admin '<пароль>'` без змін, разом із `$` |
| `DASHBOARD_HOST` | необов'язково, наприклад `traefik.zapys.example.com` (потрібен DNS-запис) |
| `HTTP_PORT`, `HTTPS_PORT` | `8000`, `8443`, **лише якщо 80/443 на сервері зайняті nginx** (§2.5) |

### 1.3 Проєкт `zapys`: `.env` застосунку

**New Project** → `zapys` (slug `zapys`), середовище `prod`, шлях `/`. Це вміст `/opt/apps/zapys/.env`. Кожен деплой рендерить його заново.

| Ключ | Значення |
|---|---|
| `APP_DOMAIN` | `zapys.example.com`, без схеми |
| `API_PUBLIC_URL` | `https://zapys.example.com`, без кінцевого `/` |
| `POSTGRES_USER` | `zapys` |
| `POSTGRES_DB` | `zapys` |
| `POSTGRES_PASSWORD` | `openssl rand -hex 32` |
| `REDIS_PASSWORD` | `openssl rand -hex 32` |
| `API_OIDC_ISSUER_URL` | `https://accounts.google.com` |
| `API_OIDC_CLIENT_ID` | з §1.4 |
| `API_OIDC_CLIENT_SECRET` | з §1.4 |
| `API_LOG_LEVEL` | `info` |

Необов'язкові: `API_SESSION_TTL` (типово `720h`), `BACKUP_KEEP` (типово `3`).

**Не** задавати:
- `API_POSTGRES_URL` і `API_REDIS_URL`: їх збирає `deploy/compose.yaml` з паролів вище;
- `WEB_ENVIRONMENT`: він уже `production` у compose;
- `API_OIDC_BACKCHANNEL_URL`, `ZAPYS_NAME`, `PROXY_NETWORK`.

Паролі hex, бо вони потрапляють в URL підключення. Після першого деплою база вже ініціалізована, і зміна `POSTGRES_PASSWORD` в Infisical сама пароль у базі не змінить (ротація: `bostud/deploys` docs/infisical.md).

### 1.4 Google OAuth client

Повна інструкція в [deployment.md](deployment.md#вхід-через-google). Коротко: Google Cloud Console → OAuth consent screen (*External*) → Credentials → OAuth client ID (*Web application*), Authorized redirect URI рівно `https://zapys.example.com/api/auth/google/callback`. Client ID і secret записати в `zapys:prod` (§1.3). Без них API не стартує.

### 1.5 Доступ identity до проєктів

- [ ] `vps-infra` → **Access Control → Machine Identities → Add** → `github-actions`, роль **Viewer**.
- [ ] `zapys` → те саме, **Viewer**.

Без доступу до `vps-infra` деплой зупиниться на першому вході в Infisical з `403`.

## 2. VPS

### 2.1 DNS

- [ ] A-запис `zapys.example.com` → `<IP>`. Якщо на сервері є IPv6, ще й AAAA.
- [ ] Перевірка: `dig +short zapys.example.com` дає `<IP>`.

### 2.2 Docker і користувач `deploy`

```bash
docker --version && docker compose version || curl -fsSL https://get.docker.com | sudo sh
id deploy || { sudo adduser --disabled-password --gecos "" deploy && sudo usermod -aG docker deploy; }
sudo install -d -m 700 -o deploy -g deploy /home/deploy/.ssh
echo "<вміст ~/.ssh/vps-deploy.pub>" | sudo tee -a /home/deploy/.ssh/authorized_keys
sudo chown deploy:deploy /home/deploy/.ssh/authorized_keys && sudo chmod 600 /home/deploy/.ssh/authorized_keys
```

Користувач `deploy` уже є на сервері з часів brands. Тоді додається лише новий публічний ключ.

Перевірка зі своєї машини, тим самим ключем, що лежить в Infisical:
```bash
ssh -i ~/.ssh/vps-deploy deploy@<IP> 'docker ps --format "{{.Names}}" | head -3'
```

### 2.3 Firewall

```bash
sudo ufw allow OpenSSH && sudo ufw allow 80,443/tcp && sudo ufw enable && sudo ufw status
```

### 2.4 Bootstrap і каталог zapys

З локальної копії `deploys`:
```bash
scp ~/projects/personal/deploys/server/bootstrap.sh <you>@<IP>:/tmp/
ssh <you>@<IP> 'sudo bash /tmp/bootstrap.sh deploy && sudo install -d -o deploy -g deploy /opt/apps/zapys'
```
Має вивести `bootstrap: OK`. Скрипт створює `/opt/traefik`, `/opt/deploys/bin`, `/opt/apps` і Docker-мережу `proxy`, а друга команда створює `/opt/apps/zapys`. Повторний запуск нічого не ламає.

### 2.5 Хто тримає 80/443

```bash
sudo ss -tlnp '( sport = :80 or sport = :443 )'
```

- **Порожньо:** Traefik стане на 80/443 сам. `HTTP_PORT`/`HTTPS_PORT` в `vps-infra:/traefik` не задавати, §4 пропустити.
- **nginx** (зараз так, бо на ньому brands і eventhub): Traefik піде на 8000/8443 (`HTTP_PORT`/`HTTPS_PORT` у §1.2), а nginx пересилатиме домен zapys на Traefik (§4). brands і eventhub лишаються на nginx, поки не настане їхня черга ([`bostud/deploys` docs/rollout.md](https://github.com/bostud/deploys/blob/main/docs/rollout.md)). Перевірити, що 8000/8443 вільні: `sudo ss -tlnp '( sport = :8000 or sport = :8443 )'` нічого не виводить.

## 3. `bostud/deploys`

### 3.1 Identity ID у workflows

```bash
cd ~/projects/personal/deploys
sed -i 's/^  INFISICAL_IDENTITY_ID: ""/  INFISICAL_IDENTITY_ID: "<Identity ID з §1.1>"/' .github/workflows/{deploy,build-push,server}.yml
grep -n 'INFISICAL_IDENTITY_ID:' .github/workflows/*.yml      # три рядки з id
git commit -am "Set the Infisical identity" && git tag -f v1
```

### 3.2 Push

```bash
git push origin main && git push -f origin v1
```

Push змінює `server.yml`, тому workflow **server** запуститься сам і поставить Traefik. Він спирається на §1 і §2, тож пушити варто лише після них. Якщо запуск упав, його можна повторити: Actions → server → Re-run.

### 3.3 Публічний репозиторій

zapys публічний, а публічний репозиторій не може викликати workflows приватного. Тому:
- [ ] github.com/bostud/deploys → Settings → General → Danger Zone → **Change visibility → Public**.
- [ ] `curl -s -o /dev/null -w '%{http_code}\n' https://api.github.com/repos/bostud/deploys` дає `200`.

Секретів у репозиторії немає. Чужий workflow, що викличе `bostud/deploys/...@v1`, отримає від Infisical `403`, бо його `repository_owner_id` не `25035960`.

### 3.4 Traefik на сервері

- [ ] Actions → **server**: останній запуск зелений. Якщо його не було, Run workflow.
- [ ] На сервері:
  ```bash
  cd /opt/traefik && docker compose ps                         # traefik (healthy), socket-proxy (running)
  docker compose logs --tail 50 traefik | grep -i level=error  # порожньо
  docker network inspect proxy --format '{{range .Containers}}{{.Name}} {{end}}'   # є traefik
  ```

## 4. Міст nginx → Traefik (лише якщо 80/443 тримає nginx)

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

Коли Traefik переходить на 80/443 (`bostud/deploys` docs/rollout.md §6), видалити міст і сертифікат:
```bash
sudo rm /etc/nginx/sites-enabled/zapys.conf /etc/nginx/sites-available/zapys.conf
sudo certbot delete --cert-name zapys.example.com
```

## 5. zapys на GitHub

- [ ] Гілка `develop` існує (`git ls-remote --heads origin develop`). Якщо її немає, створити з `main`.
- [ ] Settings → Environments → **New environment** `production` → Deployment branches and tags → **Selected branches**: `develop`, `main`.
- [ ] Settings → Secrets and variables → Actions: нічого не додавати. Старі `VPS_SSH_*` і змінну `APP_DOMAIN` новий деплой не читає; видалити їх після першого успішного запуску.
- [ ] Гілки:
  1. push `feature/traefik-deploy`;
  2. PR у `develop`. Гілка відгалужена від `feature/manual-deploy`, тому PR містить обидві зміни;
  3. перед злиттям заархівувати OpenSpec-зміни `manual-deploy` і `traefik-edge` (`openspec archive`), щоб `openspec/specs/` описував те, що буде розгорнуто;
  4. CI зелений, злити.

## 6. Перше розгортання

**Actions → deploy-manual → Run workflow**, *Use workflow from* = `develop`.

| Job | Що робить | Що бачити |
|---|---|---|
| `guard` | дозволяє лише `develop`/`main` | `deploying from develop` |
| `ci` | усі перевірки PR | зелений |
| `publish` | збирає `ghcr.io/bostud/zapys-api:<sha>` і `zapys-web:<sha>` | перший раз кілька хвилин |
| `deploy / validate inputs` | SHA і registry | |
| `deploy / deploy zapys → VPS` | вхід в Infisical (`vps-infra:/deploy`, `zapys:prod`), копіює файли в `/opt/apps/zapys`, запускає `deploy.sh` | у лозі `==> volumes`, `==> pull …`, `==> postgres and redis`, `==> backup database`, `==> migrate`, `==> start release <sha>`, `==> deployed <sha>`; далі health `https://zapys.example.com/api/readyz` = `200` |
| `smoke` | `make test-e2e-http` проти домену | зелений |

Перший деплой теж робить дамп ще порожньої бази. Це нормально.

## 7. Перевірка

Зі своєї машини:
```bash
curl -s https://zapys.example.com/api/readyz              # 200 і JSON з перевірками postgres і redis
curl -sI http://zapys.example.com | head -1               # 301/308 на https
curl -s -o /dev/null -w '%{http_code}\n' https://zapys.example.com/   # 200, web
```
У браузері: `https://zapys.example.com` → **Увійти через Google** → портал.

На сервері:
```bash
cd /opt/apps/zapys
dc='docker compose --env-file .env --env-file .deploy.env'
$dc ps                       # postgres, redis, api, web: healthy; портів на хості немає
cat .deploy.env              # IMAGE_TAG = SHA з GitHub
ls -l .env backups/          # .env -rw-------, один дамп
docker volume ls | grep zapys   # zapys-postgres-data, zapys-redis-data
```

Сертифікат Traefik: `docker compose -f /opt/traefik/compose.yaml logs traefik | grep -i zapys` не повинен містити помилок ACME. Без мосту видавцем сертифіката має бути Let's Encrypt: `curl -vI https://zapys.example.com 2>&1 | grep issuer`.

## 8. Якщо не вийшло

| Симптом | Причина | Що робити |
|---|---|---|
| `workflow was not found` / `... is not allowed to be used` у `publish` або `deploy` | `bostud/deploys` приватний або тег `v1` не на GitHub | §3.2–3.3 |
| `INFISICAL_IDENTITY_ID is empty` | Identity ID не вписано або `v1` вказує на старий коміт | §3.1–3.2 |
| `403` на «Server access» або «App settings» | identity не додана в проєкт, або subject/audience/claims не збігаються | §1.5; таблиця claims у §1.1; справжній токен покаже [actions-oidc-debugger](https://github.com/github/actions-oidc-debugger) |
| `not set in Infisical vps-infra:/deploy: …` | бракує ключів | §1.2, шлях саме `/deploy`, середовище `prod` |
| `Permission denied (publickey)` | публічний ключ не в `authorized_keys` або `VPS_SSH_KEY` вставлено неповністю | §2.2; ключ разом із рядками BEGIN/END |
| `Host key verification failed` | `VPS_SSH_KNOWN_HOSTS` від іншого хоста | §1.2, повторити `ssh-keyscan` |
| `/opt/apps/zapys does not exist` | | §2.4 |
| `unauthorized` / `denied` під час `pull` | `GHCR_READ_TOKEN` відсутній або без `read:packages` | §1.2 |
| `api` unhealthy, деплой червоний на `start` | у `.env` бракує обов'язкової змінної | `$dc logs --tail 50 api` назве її; дописати в `zapys:prod` і перезапустити |
| health `404` | Traefik не бачить контейнерів zapys або запит іде не туди | `docker network inspect proxy` (є `zapys-api-1`, `zapys-web-1`?); `dig`; §4 |
| health `502` | міст nginx шле не на той порт або Traefik не працює | §3.4, `HTTPS_PORT=8443` у `vps-infra:/traefik` |
| `/sign-in?error=failed` | redirect URI у Google не збігається з `API_PUBLIC_URL` | §1.4 |

Невдалий деплой не чіпає працюючу версію і дані. Виправити причину й запустити **deploy-manual** ще раз.

## Далі

- Релізи, відкат, бекапи, відновлення: [deployment.md](deployment.md).
- Перехід Traefik на 80/443 разом із brands і eventhub: `bostud/deploys` [docs/rollout.md](https://github.com/bostud/deploys/blob/main/docs/rollout.md). Після нього прибрати міст (§4).
