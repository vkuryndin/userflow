# UserFlow

Учебный высоконагруженный REST-сервис управления пользователями на Go. Go 1.22+, Gorilla Mux, MinIO, Prometheus, golang.org/x/time/rate.

## Запуск в VS Code (Windows / PowerShell)

Установите Go 1.22+ и расширения Go и REST Client для VS Code. В терминале из корня проекта:

```powershell
go mod tidy
go build ./...
go test ./...
```

Команда `go mod tidy` скачивает зависимости и создаёт `go.sum`. В исходном архиве его нет: среда подготовки проекта не имела доступа к Go Module Proxy.

Скопируйте `config.example.json` в `config.json`, если рабочий файл отсутствует. Для первой локальной проверки без MinIO установите `audit.storage` в `log` и выполните:

```powershell
go run .
```

Сервис доступен на `http://localhost:8080`. Откройте `requests.http` и последовательно выполните запросы через REST Client. Запрос 03 сохраняет ID созданного пользователя для следующих запросов. При перезапуске данные пользователей теряются.

## Интеграция с MinIO

В `config.json` установите `audit.storage` в `minio`, укажите `minio.endpoint`, `minio.access_key`, `minio.secret_key` и `minio.bucket`. Для TLS установите `minio.secure` в `true`. Указывайте endpoint без `http://` или `https://`. Запустите `go run .`. Сервис проверяет бакет при старте и создаёт его при отсутствии. После POST, PUT и DELETE в бакете появляются JSON-объекты `audit/YYYY/MM/DD/ACTION-<random>.json`. Уведомления и ошибки обрабатываются асинхронно и выводятся в структурированный журнал. Внешний почтовый/мессенджер-провайдер в ТЗ не определён, поэтому уведомления демонстрационные, локальные. Ошибки MinIO логируются и учитываются в метрике; автоматических повторов на уровне приложения и гарантий сохранения после аварийного завершения нет.

## API

| Метод | Маршрут | Успех |
|---|---|---|
| GET | `/api/users` | 200 |
| GET | `/api/users/{id}` | 200 |
| POST | `/api/users` | 201 |
| PUT | `/api/users/{id}` | 200 |
| DELETE | `/api/users/{id}` | 204 |
| GET | `/healthz` | 200 |
| GET | `/metrics` | 200 |

POST/PUT принимают JSON с `name` и `email`; ID назначается сервером. PUT заменяет оба поля. Некорректные данные возвращают 400, отсутствующий пользователь — 404, неподдерживаемый метод — 405, слишком большой JSON — 413, превышение лимита — 429. Имя ограничено 100 символами, email проверяется стандартным `net/mail`. Уникальность email не требуется ТЗ.

## Архитектура

- `models` — модель и валидация.
- `services` — потокобезопасное CRUD-хранилище на map/RWMutex и S3-интеграция.
- `handlers` — маршрутизация и HTTP API.
- `utils` — ограниченный пул goroutines с очередью для событий записи, ошибок и уведомлений; middleware Rate Limiting.
- `metrics` — Prometheus middleware и реестр.

GET не создаёт S3-объект: журнал аудита фиксирует изменения состояния, а чтение учитывается в HTTP-метриках. При переполнении очереди записи создают обратное давление. Для 429 используется счётчик ошибок без записи каждого отказа в очередь. Пул завершает обработку принятых событий при штатной остановке сервиса.

## Конфигурация

Настройки читаются из `config.json` (по умолчанию) или из файла, указанного через `go run . -config path/to/config.json`. Рабочий файл с паролем исключён из Git; в репозитории хранится `config.example.json` без пароля.

| Поле JSON | По умолчанию |
|---|---|
| http_addr | `:8080` |
| rate_limit.enabled | `true` |
| rate_limit.rps | `1000` |
| rate_limit.burst | `5000` |
| audit.storage | `minio` |
| audit.workers | `4` |
| audit.queue_size | `256` |
| minio.endpoint | `127.0.0.1:9000` |
| minio.access_key / minio.secret_key | задаются пользователем |
| minio.bucket | `user-audit` |
| minio.secure | `false` |

Глобальный лимит CRUD задаётся параметром `rate_limit.rps` (по умолчанию 1000 запросов/с). Параметр `rate_limit.burst` определяет ёмкость корзины токенов (по умолчанию 5000). После исчерпания токенов избыточные запросы получают HTTP 429. `/metrics` и `/healthz` не ограничиваются. Для основного нагрузочного теста Rate Limiter остаётся включённым, а лимит устанавливается выше фактической нагрузки. Отдельный короткий тест с лимитом 1000 RPS проверяет появление HTTP 429.

## Метрики

- `http_requests_total` — HTTP-запросы по методу, шаблону маршрута и статусу.
- `http_request_duration_seconds` — histogram времени ответа.
- `http_errors_total` — ответы 4xx/5xx, включая 429.
- `audit_storage_errors_total` — ошибки сохранения аудита.
- `go_*`, `process_*` — runtime и процесс.

Примеры PromQL:

```promql
sum(rate(http_requests_total[1m]))
sum(rate(http_request_duration_seconds_sum[1m])) / sum(rate(http_request_duration_seconds_count[1m]))
histogram_quantile(0.95, sum by (le) (rate(http_request_duration_seconds_bucket[1m])))
sum(rate(http_errors_total[1m]))
sum(rate(http_requests_total{status="429"}[1m]))
```

## Автоматические тесты

```powershell
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

На Windows `-race` требует включённого CGO и совместимого C-компилятора; при отсутствии можно выполнить проверку на Ubuntu. HTTP-тесты запускаются без MinIO; реальная S3-интеграция проверяется отдельно:

```powershell
go test ./services -run TestMinIOAuditIntegration -v -count=1 -args -minio-config ../config.json
```

Тест использует настройки MinIO из указанного JSON-файла (путь относительно каталога `services`), создаёт временный бакет, проверяет запись двух объектов, чтение их содержимого и удаляет бакет. Без аргумента `-minio-config` он пропускается.

## Производительность GET /api/users

С версии 1.0.2 JSON-представление списка пользователей кэшируется до следующего успешного CREATE, UPDATE или DELETE. Кэш формируется при первом чтении и публикуется атомарно; повторные чтения не требуют сортировки и JSON-сериализации. Метрики зарегистрированных CRUD-маршрутов используют сохранённые ссылки на счётчики и гистограммы. Неиспользованные серии не создаются. Rate Limiter, HTTP-коды, аудит и имена метрик остаются прежними.

В версии 1.0.3 статические маршруты сопоставляются внутри Gorilla Mux по точному пути без регулярных выражений. Middleware метрик повторно использует обёртки HTTP-ответов через `sync.Pool`. Динамические маршруты, глобальный Rate Limiter и состав метрик сохранены.

Сравнение затрат на формирование списка и benchmark полного HTTP-обработчика (без сетевого транспорта):

```powershell
go test ./services -run '^$' -bench '^BenchmarkListJSON$' -benchmem -cpu=4 -count=3
go test ./handlers -run '^$' -bench '^BenchmarkListHTTP$' -benchmem -cpu=4 -count=3
```

Для оценки сетевой производительности используется отдельный тест `wrk -t12 -c500 -d60s --latency http://localhost:8082/api/users` на запущенном Docker-контейнере.
