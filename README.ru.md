# OpenLoad

[English](README.md) | [Русский](README.ru.md)

OpenLoad — платформа нагрузочного тестирования и анализа производительности API. Она создает нагрузку, собирает показатели и отображает результаты тестов.

## Возможности

- Управление нагрузочными тестами HTTP, WebSocket и gRPC.
- Подготовка наборов данных и подстановка их значений в запросы.
- Запуск тестов по расписанию cron.
- Группировка тестов по проектам и сервисам.
- Сбор задержки, пропускной способности и частоты ошибок.
- Построение графиков и перцентилей p50, p75, p95 и p99.
- Сравнение результатов разных запусков.
- Локальная генерация нагрузки или распределение между рабочими процессами.
- Архивирование завершенных запусков в S3-совместимое хранилище.

## Быстрый запуск

Интерфейс использует Reflex 0.11.0. Требования разработки описаны ниже.

### Готовые образы Docker

Требуется Docker Desktop на Linux, macOS или Windows.

```bash
cp .env.example .env
# Windows: copy .env.example .env

docker compose up -d
```

Compose получает образы из GitHub Container Registry (GHCR). Для закрытых пакетов сначала выполните `docker login ghcr.io`.

Доступные адреса:

- веб-интерфейс: http://localhost:8180;
- API: http://localhost:8182;
- проверка работоспособности: http://localhost:8182/health;
- PostgreSQL: `localhost:5432` только в конфигурации разработки;
- ClickHouse TCP: `localhost:9001` только в конфигурации разработки.

Сервис `openload-migrate` применяет миграции до запуска сервера.

Остановите службы:

```bash
docker compose down
```

### Локальная сборка

Разместите `openload-core` и `openload-ui-reflex` в одном каталоге. Запустите:

```bash
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build
```

Для другого дерева интерфейса задайте `UI_CONTEXT`:

```bash
UI_CONTEXT=../openload-my-ui docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build
```

### Производственная конфигурация

Задайте одинаковые секреты `OPENLOAD_API_TOKEN` и `BACKEND_API_TOKEN` в `.env`. Выберите неизменяемую версию выпуска:

```bash
OPENLOAD_RELEASE_TAG=v0.1.0 docker compose -f docker-compose.yaml -f docker-compose.prod.yaml up -d
```

Производственный файл добавляет ограничения ресурсов, ротацию журналов и автоматический перезапуск.

### Флот рабочих процессов

Задайте `OPENLOAD_FLEET_TOKEN` в `.env`. Запустите master и нужное количество рабочих процессов:

```bash
docker compose -f docker-compose.yaml -f deployment/fleet.yaml up -d --scale openload-worker=4
```

Master оставляет не более доли `MASTER_LOAD_SHARE` для локальной генерации. Остальную нагрузку распределяют рабочие процессы. Без доступных процессов master выполняет весь план.

### S3-совместимое хранилище

Профиль `s3` добавляет локальное объектное хранилище:

```bash
docker compose --profile s3 up -d
```

Укажите доступный образ через `MINIO_IMAGE` и `MINIO_MC_IMAGE`, если образ по умолчанию недоступен. Можно отключить профиль и использовать существующее хранилище через `S3_ENDPOINT`.

Включите архивирование в `.env`:

```dotenv
S3_ENDPOINT=http://localhost:9000
S3_BUCKET=openload-runs
S3_REGION=us-east-1
AWS_ACCESS_KEY_ID=openload
AWS_SECRET_ACCESS_KEY=openload123
RETENTION_DAYS=7
```

Используйте внешние секреты в производственной среде. Не сохраняйте их в репозитории.

После `docker compose down -v` создайте бакет повторно:

```bash
docker compose --profile s3 up minio-init
```

### Внешние базы данных

Укажите существующие PostgreSQL и ClickHouse в `.env`:

```dotenv
COMPOSE_PROFILES=
DATABASE_URL=postgres://user:pass@your-host:5432/openload?sslmode=require
CLICKHOUSE_URL=tcp://your-clickhouse:9000/openload?username=user&password=pass
```

Запустите приложение:

```bash
docker compose up -d
```

### Локальная разработка

Запустите базы данных:

```bash
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d postgres clickhouse
```

Запустите сервер:

```bash
go run ./cmd/openload migrate
go run ./cmd/openload serve
```

В отдельном репозитории `openload-ui-reflex` выполните:

```bash
pip install --require-hashes -r requirements.txt
BACKEND_URL=http://localhost:8182 reflex run
```

Для полностью локальных проверок сервера используйте:

```bash
go test ./...
go build -o bin/openload-backend ./cmd/openload
```

## Требования

| Компонент | Версия |
|---|---|
| Go | 1.27 |
| Python | 3.14 |
| Reflex | 0.11.0 |

Reflex 0.11 требует одинакового источника для браузерных запросов в производственном режиме. Сохраняйте однопортовый режим OpenLoad. Не задавайте `deploy_url`, если публичный интерфейс использует тот же источник. При разных источниках настройте `REFLEX_DEPLOY_URL` и доверенные прокси.

## Архитектура

Система содержит два репозитория:

| Репозиторий | Назначение |
|---|---|
| `openload-core` | API, генерация нагрузки, хранение, планирование и развертывание |
| `openload-ui-reflex` | Заменяемый веб-интерфейс и клиент HTTP-контракта |

`BACKEND_URL` и необязательный `BACKEND_API_TOKEN` образуют конфигурационную связь. Интерфейс использует REST и опрос прогресса по HTTP. Он не открывает WebSocket к серверу Go.

Сервер разделяет код на четыре типа:

```
core → app → adapters
                ↑
         cmd/openload связывает реализации
```

- `core`: сущности, ошибки и порты без внешних зависимостей.
- `app`: варианты использования, зависящие только от `core`.
- `adapters`: протоколы, базы данных, HTTP, планировщик и хранилище.
- `platform`: конфигурация и общие технические средства.
- `cmd/openload`: корень компоновки.

Подробности: [архитектура на русском](docs/architecture-ru.md).

## Хранение данных

ClickHouse содержит оперативные временные ряды для панелей и недавних запусков. S3 содержит долгосрочные архивы. PostgreSQL содержит проекты, сервисы, наборы данных, расписания и метаданные запусков.

Завершенные, ошибочные и остановленные запуски можно архивировать:

- `POST /api/v1/runs/:run_id/archive`;
- `POST /api/v1/runs/:run_id/restore`;
- `POST /api/v1/projects/:project_iid/services/:service_iid/runs/archive`.

Планировщик ежедневно архивирует запуски старше `RETENTION_DAYS`. Значение `0` отключает автоматическое архивирование. Данные ClickHouse удаляются только после подтверждения загрузки в S3. Повторное восстановление безопасно.

## Основные сценарии

### Проекты и сервисы

Создайте проект и добавьте сервисы HTTP, WebSocket или gRPC. История сервиса поддерживает поиск, фильтры, сортировку и постраничный вывод.

### Наборы данных

Страница Prepare Data собирает строки через API. Режим `repeat` повторяет маршруты заданное число раз. Режим `batch` превращает элементы массива JSON в строки. Предварительный просмотр выполняет одну итерацию. Подключенный набор выдает каждому виртуальному пользователю отдельную строку.

### Сценарии и переменные

Предварительные маршруты выполняют подготовку. Основные маршруты создают измеряемую нагрузку. Завершающие маршруты выполняют очистку. Извлечения сохраняют значения из ответов. Подстановки используют их в следующих запросах. Каждый виртуальный пользователь имеет изолированные переменные.

Шаблоны `{{uuid}}`, `{{timestamp}}`, `{{random_int:1:100}}` и `{{random_string:8}}` генерируют значения для каждого запроса.

### gRPC

OpenLoad поддерживает server reflection, метаданные, извлечение и подстановку переменных, предварительные и завершающие сценарии. Каждый виртуальный пользователь использует отдельное соединение.

### WebSocket

Каждый виртуальный пользователь поддерживает постоянное соединение. Настройки включают интервал сообщений, тайм-аут чтения, проверку ответов, извлечение переменных и повторную выдачу токена при переподключении.

### Составные запуски

Составной запуск объединяет независимые вложенные запуски разных протоколов. Он поддерживает отложенный старт, общие глобальные хуки и объединенные результаты.

### Панель App Info

Страница `/app-info` показывает работоспособность хранилищ, текущую нагрузку, ресурсы процесса, пулы соединений, активность API за семь дней и состояние планировщика.

## Структура проекта

```
cmd/openload/          корень компоновки
core/                  сущности и порты
app/                   варианты использования
adapters/execution/    генераторы HTTP, WebSocket и gRPC
adapters/fleet/        координатор и рабочий процесс
adapters/http/         API и контракт OpenAPI
adapters/persistence/  PostgreSQL и ClickHouse
adapters/scheduler/    расписания и срок хранения
adapters/storage/s3/   архивирование
platform/              конфигурация и технические средства
deployment/            Docker, Compose и Kubernetes
docs/                  документация
```

## Документация

- [Русский указатель руководств](docs/ru/README.md)
- [Создание теста](docs/ru/create-test-guide.md)
- [Переменные шаблонов](docs/ru/template-variables.md)
- [Тело запроса](docs/ru/request-body.md)
- [Сценарии и переменные](docs/ru/scenarios-and-variables.md)
- [Составные запуски](docs/ru/composite-runs.md)
- [WebSocket](docs/ru/websocket.md)
- [Архитектура](docs/architecture-ru.md)

## Участие в разработке

Соблюдайте границы `core`, `app` и `adapters`. Реализации подключайте только в `cmd/openload`. Используйте `log/slog`, константы домена и общий обработчик `WriteError`. Не импортируйте `adapters` из `app`.

Перед запросом на слияние выполните:

```bash
./scripts/verify.sh
```

Команда выполняет сборку, vet, тесты и проверки архитектуры, портов и контракта.

Правила интерфейса находятся в репозитории `performance-studio/openload-ui-reflex`.
