# UserFlow

UserFlow — учебный REST-сервис управления пользователями на Go, разработанный в рамках курса по высоконагруженным системам.

Сервис поддерживает создание, чтение, изменение и удаление пользователей. Данные хранятся в оперативной памяти, события изменения данных записываются асинхронно в S3-совместимое хранилище MinIO. Для ограничения интенсивности запросов используется Rate Limiter, для мониторинга — Prometheus и Grafana.

## Используемые технологии

| Технология | Версия | Назначение |
|---|---|---|
| Go | 1.22+ (сборка на 1.26) | Разработка сервиса |
| Gorilla Mux | 1.8.1 | HTTP-маршрутизация |
| MinIO Go SDK | 7.0.76 | Работа с объектным хранилищем |
| Prometheus Client Go | 1.20.5 | Сбор метрик |
| golang.org/x/time | 0.7.0 | Ограничение интенсивности запросов |
| Docker / Docker Compose | | Сборка и развёртывание контейнера |
| GitHub Actions | | Автоматизация сборки и тестирования |
| Grafana | | Визуализация метрик |
| wrk | 4.1.0 | Нагрузочное тестирование |

## REST API

| Метод | Маршрут | Назначение | HTTP-код |
|---|---|---|---|
| GET | `/api/users` | Получение списка пользователей | 200 |
| GET | `/api/users/{id}` | Получение пользователя | 200 |
| POST | `/api/users` | Создание пользователя | 201 |
| PUT | `/api/users/{id}` | Изменение пользователя | 200 |
| DELETE | `/api/users/{id}` | Удаление пользователя | 204 |
| GET | `/healthz` | Проверка работоспособности | 200 |
| GET | `/metrics` | Метрики Prometheus | 200 |

POST и PUT принимают JSON с полями `name` и `email`. Идентификатор пользователя назначается сервером. Ошибки возвращаются в формате JSON с полем `error`: 400 — некорректные данные, 404 — ресурс не найден, 405 — неподдерживаемый метод, 413 — превышение размера тела запроса (16 KiB), 429 — превышение лимита запросов.

## Архитектура

```mermaid
flowchart TD
    Client["HTTP-клиент / wrk"]
    subgraph App["UserFlow — Docker-контейнер"]
        Router["HTTP Router — Gorilla Mux"]
        Middleware["Prometheus Middleware"]
        Limiter["Rate Limiter"]
        Handler["User Handler"]
        Service["User Service"]
        Storage[("In-Memory Storage")]
        Cache["JSON Response Cache"]
        Queue["Event Queue — Channel"]
        Workers["Worker Pool — Goroutines"]
        Audit["MinIO Audit Service"]
        Logger["Журнал и уведомления"]
        Metrics["Prometheus Registry"]
        MetricsAPI["/metrics"]
        Health["/healthz"]
        Router -->|"CRUD"| Middleware --> Limiter --> Handler
        Middleware -->|"HTTP-метрики"| Metrics
        Handler --> Service
        Service --> Storage
        Service --> Cache
        Handler -->|"Изменения и ошибки"| Queue --> Workers
        Workers -->|"CREATE / UPDATE / DELETE"| Audit
        Workers --> Logger
        Workers -->|"Ошибки аудита"| Metrics
        Router --> Health
        Router --> MetricsAPI --> Metrics
    end
    Client --> Router
    Audit --> MinIO[("MinIO — S3 Storage")]
    Prometheus["Prometheus"] -->|"Scrape"| MetricsAPI
    Grafana["Grafana"] -->|"PromQL"| Prometheus
```

HTTP-запросы обрабатываются конкурентно. Доступ к пользовательским данным синхронизируется через `sync.RWMutex`. JSON-представление списка пользователей кэшируется и пересоздаётся при первом чтении после изменения данных.

Асинхронные операции выполняются пулом goroutines через канал с ограниченной ёмкостью. События CREATE, UPDATE и DELETE сохраняются в MinIO, уведомления имитируются записями в структурированном журнале. Ошибки запросов также журналируются асинхронно; отказы HTTP 429 учитываются в метриках без помещения каждого события в очередь. При заполнении очереди отправка событий ожидает освобождения места, а при штатной остановке сервис завершает обработку принятых событий.

Rate Limiter использует алгоритм token bucket. Один лимит действует на все CRUD-маршруты, а `/healthz` и `/metrics` доступны независимо от него.

## Конфигурация и запуск

Настройки приложения хранятся в `config.json`. Шаблон — [`config.example.json`](config.example.json). Рабочий файл с учётными данными MinIO исключён из Git.

| Параметр | Значение по умолчанию |
|---|---|
| `http_addr` | `:8080` |
| `rate_limit.enabled` | `true` |
| `rate_limit.rps` | `1000` |
| `rate_limit.burst` | `5000` |
| `audit.storage` | `minio` |
| `audit.workers` | `4` |
| `audit.queue_size` | `256` |
| `minio.endpoint` | `127.0.0.1:9000` |
| `minio.access_key`, `minio.secret_key` | Учётные данные хранилища |
| `minio.bucket` | `user-audit` |
| `minio.secure` | `false` |

### Локальный запуск

Скопируйте `config.example.json` в `config.json` и установите `audit.storage` в `log` для запуска без MinIO.

```bash
go mod download
go run .
```

Сервис доступен на `http://localhost:8080`. Для ручной проверки API используется [`requests.http`](requests.http). При перезапуске приложения пользовательские данные в памяти теряются.

### Интеграция с MinIO

MinIO развёртывается отдельно. Для записи аудита установите `audit.storage` в `minio` и заполните секцию `minio`: адрес хранилища без схемы `http://` или `https://`, учётные данные, имя бакета и признак использования TLS (`secure`). При старте UserFlow проверяет подключение и создаёт бакет, если он отсутствует.

События аудита сохраняются в JSON-объектах вида `audit/YYYY/MM/DD/ACTION-<random>.json`. Ошибки записи фиксируются в журнале и метриках Prometheus. Очередь находится в памяти, автоматические повторы записи на уровне приложения не предусмотрены.

### Запуск в Docker

Готовый образ опубликован в [GitHub Container Registry](https://github.com/vkuryndin/userflow/pkgs/container/userflow). Dockerfile использует многоэтапную сборку на Go 1.26 и минимальный образ `scratch`; приложение запускается от непривилегированного пользователя.

Подготовьте `config.json`. При использовании MinIO укажите адрес хранилища, доступный из контейнера, вместо `127.0.0.1`. Файл конфигурации подключается к контейнеру в режиме только для чтения.

```bash
docker compose pull
docker compose up -d
curl http://localhost:8082/healthz
```

Docker Compose запускает UserFlow на порту 8082 хоста (8080 внутри контейнера). Для проверки API через `requests.http` измените `baseUrl` на `http://localhost:8082`.

## Тестирование

```bash
go test ./... -count=1
go test -race ./... -count=1
```

Для интеграционного теста с реальным MinIO используется отдельная команда (путь к конфигурации задан относительно каталога `services`):

```bash
go test ./services -run TestMinIOAuditIntegration -v -count=1 -args -minio-config ../config.json
```

Тест создаёт временный бакет, проверяет запись и чтение объектов аудита и удаляет тестовые данные. Race Detector выполняется в Linux с включённым CGO.

## CI/CD

Workflow [`build.yml`](.github/workflows/build.yml) запускается вручную в GitHub Actions на Ubuntu 24.04 с Go 1.26.x. Перед публикацией образа выполняются следующие проверки:

| Группа проверок | Содержание |
|---|---|
| Сборка и статический анализ | `go mod verify`, `go build`, `go vet` |
| Модульные и HTTP-тесты | Конфигурация, валидация, CRUD, кэширование, маршрутизация, обработка ошибок, метрики |
| Конкурентность | Параллельные HTTP-запросы, доступ к данным, общий Rate Limiter, переполнение очереди и остановка Worker Pool |
| Race Detector | Обнаружение гонок данных (`go test -race`) |
| MinIO Integration | Запись и чтение объектов в реальном MinIO, запущенном в Docker |
| Docker Health Check | Запуск контейнера, проверка `/healthz` и статуса `UP` |
| Docker CRUD | 8 HTTP-сценариев с проверкой кодов и содержимого ответов |
| Docker API Errors | 10 негативных сценариев, проверка JSON-ответов и состояния данных |
| Docker Audit & Notifications | Аудит CREATE, UPDATE и DELETE в MinIO, три уведомления, десять записей об ошибках в журнале |
| Docker Prometheus | 22 проверки счётчиков, гистограмм и системных метрик |
| Docker Rate Limiter | По 24 конкурентных запроса для низкого (1 RPS, burst 1) и высокого (100 000 RPS, burst 5000) лимитов, проверка HTTP 200/429 и метрик |

После успешного прохождения проверок образ публикуется в `ghcr.io/vkuryndin/userflow` с тегом из файла [`VERSION`](VERSION). Тестовые контейнеры удаляются независимо от результата workflow. Скрипты контейнерных тестов находятся в [`.github/tests/docker/`](.github/tests/docker/).

## Мониторинг

Prometheus получает метрики через `GET /metrics`. Основные показатели:

| Метрика | Назначение |
|---|---|
| `http_requests_total` | Количество HTTP-запросов; используется для расчёта RPS |
| `http_request_duration_seconds` | Гистограмма времени обработки запросов |
| `http_errors_total` | Количество ответов 4xx и 5xx, включая 429 |
| `audit_storage_errors_total` | Ошибки сохранения аудита |
| `go_*`, `process_*` | Метрики среды Go и процесса |

Для подключения к существующему Prometheus добавьте в `scrape_configs` отдельный job:

```yaml
- job_name: userflow
  scrape_interval: 5s
  scrape_timeout: 3s
  metrics_path: /metrics
  static_configs:
    - targets: ['<docker-host>:8082']
```

Готовый дашборд [`monitoring/userflow-dashboard.json`](monitoring/userflow-dashboard.json) импортируется в Grafana с подключённым источником данных Prometheus. Он отображает интенсивность запросов, задержки, HTTP-ошибки, отказы Rate Limiter и потребление ресурсов.

## Производительность

Нагрузочное тестирование `GET /api/users` выполнено на версии UserFlow 1.0.4 с помощью wrk, запущенного на той же виртуальной машине, что и Docker-контейнер.

### Конфигурация испытательного стенда

| Параметр | Значение |
|---|---|
| Процессор | Intel Core i7-11700 @ 2.50 GHz |
| Архитектура | x86_64 |
| Гипервизор | VMware |
| Виртуальные процессоры | 8 vCPU |
| Оперативная память | 16 ГБ (15 GiB по выводу `free -h`) |
| Swap | 1 GiB |
| ОС | Ubuntu 24.04.5 LTS |
| Docker Engine | 29.1.3 |
| Docker Compose | 2.40.3 |
| Сетевой режим Docker | Bridge |
| wrk | 4.1.0 (epoll) |

### Основное нагрузочное тестирование

Для тестирования лимит в `config.json` установлен на 100 000 RPS при burst 5000. Параметр `GOGC=200` задан в окружении контейнера. Для воспроизведения этой настройки добавьте к сервису `userflow` в `docker-compose.yml` секцию:

```yaml
environment:
  GOGC: "200"
```

После изменения настроек пересоздайте контейнер (`docker compose up -d --force-recreate`). Команда тестирования — 12 потоков, 500 соединений, 60 секунд:

```bash
wrk -t12 -c500 -d60s --latency http://localhost:8082/api/users
```

| Показатель | Результат |
|---|---:|
| Пропускная способность | 86 218,02 RPS |
| Средняя задержка | 6,27 мс |
| P99 | 24,23 мс |
| Успешные запросы | 5 177 332 |
| HTTP-ошибки и тайм-ауты | 0 |

Отдельным коротким тестом с лимитом 1000 RPS и burst 5000 подтверждён возврат HTTP 429 при превышении лимита. Для его воспроизведения установите `rate_limit.rps` в 1000, пересоздайте контейнер и запустите `wrk` с теми же параметрами, сократив длительность до 15 секунд (`-d15s`).

Кэширование JSON, оптимизация маршрутизации и повторное использование объектов сократили затраты на обработку `GET /api/users`. В микробенчмарке HTTP-обработчика время операции снизилось примерно на 44%, выделение памяти — с 888 до 16 байт, число аллокаций — с 9 до 1. Микробенчмарк измеряет обработку запроса без сетевого транспорта.
