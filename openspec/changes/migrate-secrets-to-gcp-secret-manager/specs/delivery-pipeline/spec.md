# Spec Delta

## MODIFIED Requirements

### Requirement: Секрети доступу до сервера
Доступ до сервера (`vps-ssh-*`, `ghcr-read-token`) і `.env` застосунку (`zapys-env`, лише для environment `production`) SHALL зберігатися в Google Secret Manager і читатися через Workload Identity Federation, без статичних секретів у репозиторії. Секрети MUST NOT потрапляти в лог, а SSH MUST перевіряти ключ сервера за `vps-ssh-known-hosts`. `.env` на сервері SHALL оновлюватися з останньої версії `zapys-env` при кожному розгортанні, попередній MUST лишатися як `.env.prev`.

#### Scenario: Відсутній секрет доступу
- **GIVEN** секрет `vps-ssh-key` не існує в Secret Manager або workflow не має до нього доступу
- **WHEN** оператор запускає розгортання з `main`
- **THEN** workflow завершується з помилкою, яка називає секрет `vps-ssh-key`, до будь-якого звернення до сервера

#### Scenario: Ключ сервера змінився
- **GIVEN** `vps-ssh-known-hosts` містить відбиток, що не збігається з ключем сервера
- **WHEN** запускається розгортання
- **THEN** SSH-з'єднання відхиляється, і на сервері нічого не змінюється

#### Scenario: Відбиток не задано
- **GIVEN** секрет `vps-ssh-known-hosts` не існує або порожній
- **WHEN** запускається розгортання
- **THEN** workflow завершується з помилкою, яка називає `vps-ssh-known-hosts`, до будь-якого звернення до сервера, і ключ сервера не береться з `ssh-keyscan`

#### Scenario: Налаштування змінено
- **GIVEN** оператор додав нову версію секрету `zapys-env` зі зміненим значенням
- **WHEN** запускається розгортання
- **THEN** контейнери нової версії отримують нове значення, а попередній `.env` лежить у `.env.prev`

#### Scenario: Виклик з іншого environment
- **GIVEN** job розгортання zapys виконується не в environment `production`
- **WHEN** workflow читає `zapys-env`
- **THEN** Google відмовляє в доступі, workflow завершується з помилкою, яка називає `zapys-env`, і на сервері нічого не змінюється

#### Scenario: Секрети не видно в лозі
- **WHEN** розгортання завершується, успішно чи з помилкою
- **THEN** лог workflow не містить значень `vps-ssh-key`, `ghcr-read-token`, паролів і client secret із `zapys-env`
