---
status: accepted
---

# Секрети розгортання в Google Secret Manager через Workload Identity Federation

Доступ до сервера (`vps-ssh-*`, `ghcr-read-token`) і `.env` застосунку (`zapys-env`) зберігаються в Google Secret Manager того самого Google Cloud project, де живе OAuth client входу через Google. GitHub Actions читає їх без статичних ключів: OIDC-токен job-а обмінюється на федеративний токен через Workload Identity Federation, а provider пускає лише workflows із `bostud/deploys`. Доступ видається на кожен секрет окремо; `zapys-env` читає лише job zapys в environment `production`. Логіку читання тримає спільний `bostud/deploys@v2`, тож у репозиторії zapys немає ні секретів, ні коду роботи з ними, а наявність і доступність усіх секретів перевіряється до першого звернення до сервера. Так секрети живуть поряд з іншою інфраструктурою Google, яку zapys і так потребує, а не в окремому сервісі з власним обліковим записом і identity.

## Considered Options

- **Infisical Cloud (`deploys@v1`).** Відхилено: окремий сервіс з власною організацією, machine identity і доступами поряд з Google Cloud, який потрібен для входу так чи інакше; до першого розгортання він так і не був доналаштований.
- **GitHub Actions secrets у кожному репозиторії.** Відхилено: доступ до сервера дублюється в кожному репозиторії застосунку, ротація ключа означає правки в кількох місцях, а `.env` довелося б складати зі змінних вручну.
- **Сервісний акаунт Google з JSON-ключем у GitHub.** Відхилено: довгоживучий ключ у репозиторії — саме те, чого уникає WIF.
