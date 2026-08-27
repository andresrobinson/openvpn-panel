# План: OpenVPN Admin Panel — опенсорсная графическая панель управления

## 1. Идея и мотивация

OpenVPN Access Server (платная) — ~$15/пользователь/год. OpenVPN Community Edition —
мощный, но без GUI. Существующие опенсорсные панели либо заброшены (OpenVPN-Admin
на 957★ — архив с 2023), либо сырые, либо проприетарные. Ниша свободна.

**Цель:** полнофункциональная панель с управлением пользователями, PKI, мониторингом
активных подключений, историей трафика, генерацией .ovpn конфигов.

---

## 2. Архитектура

```
┌─────────────────────────────────────────────────────────────────────────┐
│                         Docker / bare-metal                            │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                         │
│  ┌─────────────┐    TCP 7505      ┌──────────────────────────────────┐  │
│  │ OpenVPN      │◄──────────────► │  Go Backend (Gin)                │  │
│  │ Community    │   loopback      │  ┌────────────────────────────┐  │  │
│  │ Edition      │                 │  │ Management Gateway (MIG)   │  │  │
│  │              │                 │  │ • persistent conn к mgmt   │  │  │
│  │ Config:      │   status file   │  │ • обработка событий         │  │  │
│  │  management  │◄─────────────── │  │ • command queue             │  │  │
│  │  127.0.0.1   │   /tmp/openvpn  │  └────────────────────────────┘  │  │
│  │  7505        │   -status       │  ┌────────────────────────────┐  │  │
│  │              │                 │  │ PKI Engine (crypto/x509)   │  │  │
│  │  client-     │                 │  │ • генерация CA, серт., CRL  │  │  │
│  │  connect     │  exec          │  │ • полный lifecycle ключей   │  │  │
│  │  script ─────┼──────────────► │  └────────────────────────────┘  │  │
│  │              │                 │  ┌────────────────────────────┐  │  │
│  │  auth-user-  │  exec Go bin   │  │ AUTH Proxy                 │  │  │
│  │  pass-verify ├──────────────► │  │ • auth-user-pass-verify    │  │  │
│  │              │                 │  │ • fallback cache           │  │  │
│  └─────────────┘                 │  └────────────────────────────┘  │  │
│                                  │  ┌────────────────────────────┐  │  │
│                                  │  │ WebSocket Hub             │  │  │
│                                  │  │ • broadcast событий       │  │  │
│                                  │  │ • real-time connections   │  │  │
│                                  │  └────────────────────────────┘  │  │
│                                  │  ┌────────────────────────────┐  │  │
│                                  │  │ SQLite / BoltDB           │  │  │
│                                  │  │ • users, certs, sessions  │  │  │
│                                  │  └────────────────────────────┘  │  │
│                                  └──────────┬───────────────────────┘  │
│                                           │                          │
│                                   REST + WS│                          │
│                                           │                          │
│                                  ┌────────▼───────────────────────┐  │
│                                  │  Vue 3 + Vite + Tailwind       │  │
│                                  │  SPA Frontend                   │  │
│                                  └────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────────────┘
```

### Стек технологий

| Компонент | Технология | Обоснование |
|---|---|---|
| **Бэкенд** | Go 1.22+ (Gin) | Один бинарник, нет зависимостей, отличная работа с WebSocket и exec |
| **Фронтенд** | Vue 3 + Vite + Tailwind | SPA, Composition API, реактивность для мониторинга в реальном времени |
| **База** | SQLite (modernc.org/sqlite) | Чистый Go, без CGo, без сервера, хватает для single-server |
| **Real-time** | gorilla/websocket + Hub pattern | Стандартный broadcast для событий OpenVPN |
| **PKI** | Go crypto/x509 (без Easy-RSA) | Полный контроль, никаких shell-зависимостей, быстрее |

---

## 3. Ключевые компоненты (Game Plan)

### 3.1 Management Gateway (MIG)

**Проблема:** Management Interface OpenVPN — однопоточный (только 1 клиент),
без TLS, без аутентификации, на TCP 7505 loopback.

**Решение:** MIG — модуль, который:
- Держит постоянное соединение с mgmt (единственный клиент)
- Принимает команды от других горутин через каналы (thread-safe)
- Парсит push-события (`>BYTECOUNT_CLI:`, `>CLIENT:CONNECT`, `>DISCONNECT`)
- Публикует события в WebSocket Hub

```go
type MIG struct {
    conn     net.Conn
    cmdChan  chan migCommand
    events   chan Event
    done     chan struct{}
}

type migCommand struct {
    cmd      string
    response chan string
}
```

**Конфигурация OpenVPN:**
```ini
management 127.0.0.1 7505
management-log-cache 250
management-up-down
management-signal
```

### 3.2 PKI Engine (Go-native)

**Проблема:** Easy-RSA требует shell, bash, OpenSSL, отдельный PKI-каталог,
медленный, сложный контроль ошибок.

**Решение:** Встроенная PKI на Go `crypto/x509`.

**Что генерируем:**

| Тип | KeyUsage | ExtKeyUsage | Срок |
|---|---|---|---|
| **CA** | `CertSign \| CRLSign` | — | 10 лет |
| **Server** | `DigitalSignature \| KeyEncipherment` | `ServerAuth` | 5 лет |
| **Client** | `DigitalSignature` | `ClientAuth` | 3 года |

```go
func GenerateCA() (*x509.Certificate, *rsa.PrivateKey, error)
func GenerateClientCert(cn string, caCert *x509.Certificate, caKey *rsa.PrivateKey) (
    *x509.Certificate, *rsa.PrivateKey, error)
func GenerateServerCert(cn string, caCert *x509.Certificate, caKey *rsa.PrivateKey) (
    *x509.Certificate, *rsa.PrivateKey, error)
func RevokeCert(serial *big.Int, crlList *[]pkix.RevokedCertificate)
func GenerateCRL(caCert, caKey) []byte
```

Все PEM-файлы хранятся на диске: `pki/ca.crt`, `pki/ca.key` (зашифрован),
`pki/issued/<cn>.crt`, `pki/private/<cn>.key`.

### 3.3 Auth User-Pass Verify (Go binary)

**Проблема:** Нужна авторизация VPN-пользователей. OpenVPN поддерживает
`auth-user-pass-verify` — вызов внешнего скрипта.

**Решение:** Компилируем маленький Go-бинарник, который:
1. Читает username/password (через файл или env)
2. Делает HTTP-запрос к API бэкенда (`POST /api/auth/verify`)
3. Возвращает exit code 0 (успех) или 1 (отказ)

ИЛИ (без HTTP, для максимальной надёжности):
- Читает локальный SQLite через shared cache
- Подписывает токен HMAC — бэкенд пишет токен, бинарник проверяет

**Конфигурация OpenVPN:**
```ini
script-security 3
auth-user-pass-verify /opt/ovpn-panel/bin/auth-verify via-file
tmp-dir /dev/shm
```

**Проблема:** Если панель не работает, новые подключения невозможны.

**Решение:**
1. Кеш последних N успешных auth-проверок (файл на диске) — работает даже при недоступности API
2. Включить `--duplicate-cn` — старые сессии продолжают работать
3. Graceful degradation: при ошибке HTTP допускаем по сертификату

### 3.4 Мониторинг подключений

**Два параллельных источника:**

1. **Status file** — OpenVPN пишет `status-version 3` каждые N секунд.
   - Парсим: CLIENT_LIST с CommonName, адресами, байтами, временем
   - Плюс: всегда доступен, даже если mgmt не подключён
   - Минус: polling, не мгновенный

2. **Management Interface events** (через MIG):
   - `>CLIENT:CONNECT,<CID>,<CID_KID>` — клиент начинает подключение
   - `>CLIENT:ESTABLISHED,<CID>,<CID_KID>` — успешно подключён
   - `>CLIENT:DISCONNECT,<CID>,<CID_KID>` — отключился
   - `>BYTECOUNT_CLI:<CID>,<IN>,<OUT>` — трафик (раз в N сек)
   - Эти события → WebSocket → фронтенд мгновенно

**Client-connect/disconnect скрипты:**
- `--client-connect` пишет запись в connections_log: `INSERT INTO connections (common_name, virtual_addr, real_addr, connected_at)`
- `--client-disconnect` обновляет: `UPDATE connections SET disconnected_at=NOW(), bytes_in=..., bytes_out=..., duration=...`

### 3.5 Генерация .ovpn конфигов

При создании/скачивании пользователя:

```
client
dev tun
proto udp
remote {{SERVER_HOST}} {{SERVER_PORT}}
resolv-retry infinite
nobind
persist-key
persist-tun
remote-cert-tls server
cipher AES-256-GCM
data-ciphers AES-256-GCM:AES-128-GCM
verb 3

<ca>
{{CA_CERT_PEM}}
</ca>
<cert>
{{CLIENT_CERT_PEM}}
</cert>
<key>
{{CLIENT_KEY_PEM}}
</key>

; Опционально: auth-user-pass (если используется)
; <auth-user-pass>
; {{USERNAME}}
; {{PASSWORD}}
; </auth-user-pass>
```

Файл генерируется на лету и отдаётся через HTTP download (не хранится на диске).

### 3.6 База данных (SQLite)

```sql
-- Администраторы веб-панели
CREATE TABLE admin_users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    totp_secret TEXT,
    role TEXT DEFAULT 'admin',
    created_at TEXT DEFAULT (datetime('now'))
);

-- VPN-пользователи
CREATE TABLE vpn_users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    common_name TEXT UNIQUE NOT NULL,
    username TEXT UNIQUE,
    password_hash TEXT,
    email TEXT,
    enabled INTEGER DEFAULT 1,
    created_at TEXT DEFAULT (datetime('now')),
    expires_at TEXT,
    notes TEXT
);

-- Сертификаты
CREATE TABLE certificates (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER REFERENCES vpn_users(id),
    serial_hex TEXT UNIQUE NOT NULL,
    type TEXT DEFAULT 'client',
    status TEXT DEFAULT 'valid',    -- valid | revoked | expired
    issued_at TEXT DEFAULT (datetime('now')),
    expires_at TEXT NOT NULL,
    fingerprint_sha256 TEXT
);

-- Подключения (лог сессий)
CREATE TABLE connections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER REFERENCES vpn_users(id),
    common_name TEXT NOT NULL,
    virtual_addr TEXT,
    real_addr TEXT,
    connected_at TEXT DEFAULT (datetime('now')),
    disconnected_at TEXT,
    bytes_in INTEGER DEFAULT 0,
    bytes_out INTEGER DEFAULT 0,
    duration_seconds INTEGER
);

-- Срезы трафика для графиков (по минутам)
CREATE TABLE traffic_samples (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    connection_id INTEGER REFERENCES connections(id),
    user_id INTEGER REFERENCES vpn_users(id),
    ts TEXT DEFAULT (datetime('now')),
    bytes_in INTEGER DEFAULT 0,
    bytes_out INTEGER DEFAULT 0
);

-- Настройки панели
CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT
);
```

### 3.7 REST API

```
POST   /api/auth/login                  → JWT
GET    /api/auth/me                    → профиль админа
POST   /api/auth/verify                → auth-user-pass-verify (внутренний)

GET    /api/admin/users                → список админов
POST   /api/admin/users                → создать админа
DELETE /api/admin/users/:id            → удалить админа

GET    /api/vpn/users                  → список VPN-пользователей
POST   /api/vpn/users                  → создать + сгенерировать сертификат
PUT    /api/vpn/users/:id              → редактировать
DELETE /api/vpn/users/:id              → удалить (+ отозвать сертификат)
POST   /api/vpn/users/:id/revoke       → отозвать сертификат
POST   /api/vpn/users/:id/enable       → включить
POST   /api/vpn/users/:id/disable      → отключить

GET    /api/certificates               → список всех сертификатов
GET    /api/certificates/:id/download  → .ovpn файл

GET    /api/connections                → история подключений
GET    /api/connections/active         → активные сейчас
GET    /api/connections/stats          → агрегаты (сегодня, неделя, месяц)

GET    /api/traffic?period=24h         → данные для графика трафика

GET    /api/server/info                → версия OpenVPN, аптайм
POST   /api/server/reload              → SIGHUP
POST   /api/server/restart             → SIGTERM + systemctl

GET    /api/logs?limit=100&since=&level= → логи OpenVPN
```

### 3.8 Frontend (Vue 3)

**Маршруты:**
```
/login
/dashboard       — статистика: активные, трафик за 24ч, графики, предупреждения
/users           — список VPN-пользователей (вкл/выкл, удалить, скачать .ovpn)
/users/:id       — детали пользователя
/certificates    — все сертификаты, сроки, статусы
/connections     — активные подключения в реальном времени
/connections/history — история сессий
/server          — информация о сервере, управление (reload/restart)
/logs            — просмотр логов OpenVPN
/settings        — настройки панели
/admin/users     — управление администраторами
```

**WebSocket-события (фронтенд):**
```typescript
// Через VueUse useWebSocket
interface WsEvent {
  type: 'connection:connected' | 'connection:disconnected' | 'traffic:update' | 'server:log';
  payload: Record<string, any>;
  timestamp: string;
}
```

**Компоненты:**
- `AppLayout` — sidebar навигация + шапка
- `DashboardWidget` — карточки метрик (активные, сегодня, всего)
- `TrafficChart` — график трафика (SVG/CSS или Chart.js)
- `UsersTable` — таблица с поиском, фильтром, инлайн toggle
- `ConnectionsTable` — real-time обновляемая таблица
- `CertStatusBadge` — цветовой индикатор (valid/revoked/expiring)
- `OvpnDownloadBtn` — кнопка скачивания конфига
- `LogViewer` — терминальный просмотр логов

---

## 4. Камни преткновения и решения

| № | Камень | Решение |
|---|---|---|
| 1 | **Mgmt interface: только 1 клиент** | MIG — единственный persistent-клиент; все команды через него с очередью |
| 2 | **CA key — если скомпрометирован, всё пропало** | Хранить с AES-256-GCM шифрованием; passphrase в env файле; НЕ хранить в БД |
| 3 | **auth-user-pass-verify — если панель упала, никто не подключится** | Кеш успешных auth на диске (last 100); при ошибке HTTP — fallback на кеш |
| 4 | **OpenVPN не хранит историю сессий** | client-connect/disconnect скрипты пишут в SQLite; mgmt bytecount для per-minute трафика |
| 5 | **Status file парсинг — race condition** | Читать атомарно (copy-on-write: читаем, потом проверяем размер) + блокировка |
| 6 | **PKI через shell (Easy-RSA) — хрупко** | Go crypto/x509 — никаких shell-зависимостей |
| 7 | **CRL — OpenVPN не перечитывает CRL автоматически** | После revoke → gen CRL → `signal SIGHUP` → OpenVPN перечитывает |
| 8 | **Нет встроенного rate-limit на логин** | Добавить middleware на `/api/auth/login` (fail2ban-style) |
| 9 | **XSS через common_name (пользователь сам контролирует CN)** | Экранировать при выводе; CN генерируется сервером, не от клиента |
| 10 | **Большое количество подключений — статус-файл может быть огромным** | Парсить построчно, не загружать в память целиком |
| 11 | **OpenVPN версии — различия в статус-файле** | Поддержка версий 2.x, 3.x через автоопределение заголовка |
| 12 | **Синхронизация Easy-RSA (если используем) — только один процесс** | flock() на pki/ каталог + очередь задач |

---

## 5. Структура проекта

```
ovpn-panel/
├── cmd/
│   ├── server/               # Основной бинарник панели
│   │   └── main.go
│   └── auth-verify/          # auth-user-pass-verify бинарник
│       └── main.go
├── internal/
│   ├── api/                  # HTTP handlers (Gin)
│   │   ├── router.go
│   │   ├── auth.go
│   │   ├── users.go
│   │   ├── certs.go
│   │   ├── connections.go
│   │   ├── server.go
│   │   └── logs.go
│   ├── db/                   # SQLite layer
│   │   ├── db.go             # инициализация, миграции
│   │   ├── users.go
│   │   ├── certs.go
│   │   └── connections.go
│   ├── pki/                  # PKI Engine
│   │   ├── ca.go             # CA generation
│   │   ├── cert.go           # issue/revoke cert
│   │   ├── crl.go            # Certificate Revocation List
│   │   └── ovpn.go           # .ovpn generation
│   ├── mgmt/                 # Management Interface Gateway
│   │   ├── mig.go            # persistent connection + command queue
│   │   ├── parser.go         # парсинг ответов и событий
│   │   └── events.go         # типы событий
│   ├── monitor/              # Мониторинг
│   │   ├── statusfile.go     # парсинг статус-файла
│   │   ├── scripts.go        # client-connect/disconnect обработка
│   │   └── traffic.go        # агрегация трафика
│   ├── ws/                   # WebSocket Hub
│   │   ├── hub.go
│   │   └── client.go
│   └── model/                # общие типы
│       └── types.go
├── web/                      # Vue 3 frontend
│   ├── src/
│   │   ├── views/
│   │   ├── components/
│   │   ├── stores/           # Pinia
│   │   ├── composables/      # useWebSocket, useApi
│   │   └── router/
│   ├── index.html
│   ├── vite.config.ts
│   └── package.json
├── hack/                     # скрипты
│   └── status-example.txt    # пример статус-файла для тестов
├── docker-compose.yml
├── Dockerfile
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

---

## 6. Дорожная карта (Этапы)

### Phase 1: MVP (базовое управление + PKI)

| Задача | Время |
|---|---|
| Go backend: каркас, Gin, SQLite, миграции | 1 день |
| PKI Engine: генерация CA, сертификатов, CRL | 2 дня |
| Admin auth (JWT), VPN user CRUD API | 1 день |
| .ovpn config generation + download | 1 день |
| Vue 3 frontend: layout, login, users list, cert download | 2 дня |
| **Итого Phase 1** | **~7 дней** |

### Phase 2: Мониторинг и real-time

| Задача | Время |
|---|---|
| Management Interface Gateway (MIG) | 2 дня |
| Status file parser | 1 день |
| WebSocket Hub (Go) + интеграция с Vue | 1 день |
| client-connect/disconnect scripts | 1 день |
| Dashboard page с графиками | 2 дня |
| Connection history + traffic samples | 1 день |
| **Итого Phase 2** | **~8 дней** |

### Phase 3: Продвинутые функции

| Задача | Время |
|---|---|
| Server info + reload/restart API | 1 день |
| Log viewer (сбор/хранение/просмотр логов) | 1 день |
| Cert expiration warnings + notifications | 1 день |
| Admin user management | 0.5 дня |
| Settings page | 0.5 дня |
| **Итого Phase 3** | **~4 дня** |

### Phase 4: Production-ready

| Задача | Время |
|---|---|
| Docker + Docker Compose | 1 день |
| Makefile, CI, README | 1 день |
| Auth fallback cache | 0.5 дня |
| TOTP 2FA for admin | 1 день |
| Rate limiting, security hardening | 1 день |
| Покрытие тестами (Go + Vue) | 2 дня |
| **Итого Phase 4** | **~6 дней** |

---

## 7. Альтернативы, которые мы рассмотрели

| Альтернатива | Почему НЕТ |
|---|---|
| **Python/Flask** | Тяжелее деплой (pip, venv), хуже concurrency для WebSocket + mgmt |
| **Node.js** | Не подходит для системных операций (exec, file I/O, signal handling) |
| **Easy-RSA через shell** | Зависимость от OpenSSL/shell, медленно, плохая обработка ошибок |
| **MySQL/Postgres** | Избыточно для single-server; SQLite без CGo — идеально |
| **React/Next.js** | Тяжелее для простой SPA; Vue 3 легче и реактивнее для real-time |
| **OpenVPN status v2** | v3 даёт больше данных (байты, cipher), разница минимальна |

---

## 8. Безопасность (Security Checklist)

- [x] CA key зашифрован AES-256-GCM, passphrase в отдельном файле (не в БД)
- [x] Management interface только на loopback (127.0.0.1)
- [x] Все API эндпоинты (кроме login) защищены JWT
- [x] CSRF через SameSite Strict + cookie-based JWT
- [x] Rate limit на `/api/auth/login` (5 попыток/мин)
- [x] Password hashing: bcrypt (admin) / argon2 (vpn users)
- [x] Все .ovpn файлы генерируются на лету (не хранятся на диске)
- [x] CRL генерируется после каждой revoke, SIGHUP принудительно
- [x] Frontend через Content-Security-Policy headers
- [x] SQLite WAL mode — безопасные конкурентные чтения

---

## 9. Что будет в первой версии (Scope)

**Будет:**
- Управление VPN-пользователями (CRUD + enable/disable)
- Автоматическая PKI (CA, сертификаты, отзыв)
- Скачивание .ovpn конфигов с встроенными сертификатами
- Дашборд с активными подключениями и трафиком
- История сессий
- Веб-интерфейс администратора
- Docker Compose для быстрого развёртывания

**НЕ будет (но можно потом):**
- Multi-сервер (Cluster)
- LDAP/AD интеграция
- TOTP 2FA (Phase 4)
- Prometheus метрики
- WireGuard (это отдельный продукт)
- OpenVPN DCO (Data Channel Offload)
- Мобильное приложение

---

## 10. Следующий шаг

План готов. Если ты согласен с архитектурой — переходим к реализации Phase 1:
1. Инициализация Go-проекта + SQLite
2. PKI Engine (генерация CA + сертификаты)
3. API + фронтенд (базовый CRUD)