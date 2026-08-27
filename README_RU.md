# OpenVPN Panel

Веб-панель для управления OpenVPN сервером. Создавай пользователей, раздавай
.ovpn конфиги, смотри кто подключён прямо сейчас и сколько трафика ушло — всё
в браузере, без покупки Access Server.

## Зачем

OpenVPN Access Server — дорогой, лицензия считается за пользователей. Community
Edition бесплатный и мощный, но управлять сертификатами и пользователями
приходится через SSH ручками (Easy-RSA, OpenSSL). Существующие опенсорсные
панели либо заброшены, либо сырые для ежедневной работы. Этот проект пытается
закрыть эту дыру.

## Что умеет

- **Управление пользователями** — добавить, включить/отключить, удалить
- **PKI автоматически** — CA, клиентские сертификаты и CRL генерируются на
  Go, без Easy-RSA, без команд в терминале
- **Скачивание .ovpn** — конфиг собирается на лету, сертификаты уже внутри,
  готов к импорту в любой клиент
- **Живой мониторинг подключений** — кто подключён, с какого IP, сколько
  трафика, какой шифр
- **История сессий** — каждая сессия логируется с длительностью и объёмом
  трафика
- **Реестр сертификатов** — серийники, отпечатки, сроки годности, отозвать
  в один клик
- **Админка с JWT** — своя база администраторов панели

## Стек

| Слой | Технология |
|---|---|
| Бэкенд | Go (Gin) |
| Фронтенд | Vue 3, Vite, Tailwind CSS |
| База | SQLite (чистый Go, без CGo) |
| Real-time | WebSocket (gorilla/websocket) |
| PKI | crypto/x509 (встроен в Go) |

## Быстрый старт

### 1. Установи OpenVPN и включи management-интерфейс

Допиши в конфиг сервера и перезапусти OpenVPN:

```
management 127.0.0.1 7505
status /var/log/openvpn/status.log 5
status-version 3
```

### 2. Запусти панель

```
go build ./cmd/server
export JWT_SECRET="придумай-длинную-строку"
export CA_PASSPHRASE="пароль-ключа-CA"
./server -addr :8080 -db panel.db -pki pki \
  -mgmt 127.0.0.1:7505 -status /var/log/openvpn/status.log
```

При первом запуске создаётся CA и директория `pki/`. Ключ CA шифруется
указанным passphrase.

### 3. Фронтенд

```
cd web
npm install
npm run dev
```

Открой http://localhost:8080 — в дев-режиме фронтенд проксирует запросы
на :8080.

### 4. Первый администратор

Сразу после запуска в панели нет администраторов. Проще всего создать первого
прямо в SQLite:

```
sqlite3 panel.db "INSERT INTO admin_users (username, password_hash) VALUES ('admin', '\$2y\$05\$...');"
```

Потом хеш пароля можно сгенерировать любой утилитой (например, htpasswd или
bcrypt CLI). В планах — `make create-admin`.

## Параметры запуска

| Флаг | Переменная окружения | По умолчанию | Описание |
|---|---|---|---|
| `-addr` | | `:8080` | Адрес панели |
| `-db` | | `panel.db` | Путь к SQLite |
| `-pki` | | `pki` | Директория PKI (CA + сертификаты) |
| `-mgmt` | | `127.0.0.1:7505` | Management-интерфейс OpenVPN |
| `-status` | | *(пусто)* | Путь к status-файлу OpenVPN |
| `-jwt-secret` | `JWT_SECRET` | *(обязательно)* | Секрет для JWT-токенов |
| `-ca-pass` | `CA_PASSPHRASE` | *(пусто)* | Пароль для ключа CA |

## Как это работает

- Бэкенд держит одно постоянное соединение с management-интерфейсом OpenVPN
  и пропускает все команды через одну очередь. Это обходит ограничение:
  management принимает только одного клиента.
- Watcher опрашивает status-файл OpenVPN (v3) — так мониторинг работает даже
  если management-интерфейс недоступен.
- PKI реализована на Go crypto/x509: панель сама себе CA. Сертификаты
  используют key usages, которые ожидает OpenVPN (сервер: `serverAuth`,
  клиент: `clientAuth`). Easy-RSA вообще не нужен.
- client-connect/disconnect скрипты можно подключить для более детальной
  истории сессий.

## Структура проекта

```
cmd/server          точка входа панели
cmd/auth-verify     хелпер для auth-user-pass-verify (опционально)
internal/api        HTTP-обработчики (Gin)
internal/db         SQLite, схема, миграции
internal/pki        CA + сертификаты + CRL
internal/mgmt       шлюз management-интерфейса
internal/monitor    watcher статус-файла, агрегация трафика
internal/ws         WebSocket хаб
internal/model      общие типы
web/                Vue 3 фронтенд
hack/               пример статус-файла для разработки
```

## Разработка

```
make build          # собрать бинарники
make run-with-status  # запустить панель на тестовом статус-файле
make test
go vet ./...
```

Для проверки парсинга статус-файла без живого VPN:

```
./server -addr :8080 -db panel.db -pki pki -status hack/status-example.txt \
  -jwt-secret "dev-secret"
```

## Планы

- [x] CRUD пользователей, PKI, генерация .ovpn
- [x] Мониторинг через статус-файл, история подключений
- [ ] auth-user-pass-verify + fallback-кеш
- [ ] Перезагрузка/рестарт сервера через management
- [ ] Просмотр логов
- [ ] TOTP-аутентификация для админов
- [ ] Docker Compose
- [ ] Несколько серверов

## Windows Server

Готовый **setup.exe** установщик для Windows Server собирается автоматически
в GitHub Actions при каждом пуше (и по `workflow_dispatch` вручную).
Забрать результат можно из артефактов сборки или из релиза по тегу.

### Что делает установщик

- Копирует `ovpn-panel.exe` (с веб-интерфейсом внутри — один бинарник) и
  `auth-verify.exe` в `C:\Program Files\OVPN Panel\`
- Генерирует случайный JWT-секрет и пишет `panel.conf`
- Регистрирует и запускает **Windows-сервис** `OVPNPanel` (автостарт)
- Создаёт первую учётную запись администратора прямо в мастере
- Удаление через «Установку и удаление программ» снимает сервис

### Сборка вручную

```
# на Windows с Go 1.22+ и Node 20+
cd web && npm ci && npm run build
mkdir ..\cmd\server\webdist
copy web\dist\* ..\cmd\server\webdist\
cd ..
go build -o bin\ovpn-panel.exe ./cmd/server
go build -o bin\auth-verify.exe ./cmd/auth-verify
# затем скомпилировать install\panel.iss через Inno Setup 6
```

### Управление сервисом

```
ovpn-panel.exe -service install -config "C:\Program Files\OVPN Panel\panel.conf"
ovpn-panel.exe -service remove
```

### Первый запуск

Откройте `http://localhost:8080` и войдите с учётными данными, которые указали
при установке. В настройках панели укажите адрес вашего OpenVPN-сервера.
Для auth-user-pass пропишите в конфиг OpenVPN путь к `auth-verify.exe`.

## Лицензия

MIT