# OpenLoad — план рефакторинга

Актуально на **2026-09-24**. Документ описывает текущее состояние и дальнейшие шаги.
Англоязычные детали: `docs/ARCHITECTURE.md`, `AGENTS.md`, `HANDOVER.md` в репозитории `openload-core`.

---

## 0. Зачем всё это

Три требования, которые важнее количества репозиториев:

1. **Заменяемость.** Другой фронтенд (например, React) должен подключаться как новая деталь,
   а не как переписывание продукта. То же — для БД, хранилища, протоколов.
2. **Понятность.** «Хочу изучать продукт по коду», «хочу видеть архитектуру, а не общую картину».
3. **Простота.** Redundancy / reliability / flexibility — но без лишней сложности.

Отсюда главный вывод, изменивший первоначальный план:

> **Заменяемость обеспечивают порты и одна точка сборки, а не дробление на репозитории.**

Семь репозиториев ухудшили бы пункт 2: семь клонов, семь графов, поиск не работает между
границами. Поэтому цель — **два репозитория**, а швы — внутри кода.

---

## 1. Договорённость: два репозитория

| Репозиторий | Что это | Видимость | Состояние |
|---|---|---|---|
| `performance-studio/openload` | **Старый монорепозиторий. Заморожен.** Эталон, к которому можно вернуться. | private | ветка `feat/distributed-load-generation`, коммит `60d6743`, не изменялся |
| `performance-studio/openload-core` | **Продукт**: бэкенд, контракт API, деплой. | private | `main` = замороженная база; работа — в ветке `refactor/pluggable-architecture` |
| `performance-studio/openload-ui-reflex` | **UI** на Reflex. Заменяемый потребитель API. | private | `main` запушен, 102 коммита истории UI, 119 файлов |

**Связь между core и UI — узкая намеренно:** только `BACKEND_URL` и REST-контракт.
27 эндпоинтов `/api/v1`, без авторизации, CORS `*`, **без websocket между UI и бэкендом**
(живой прогресс — HTTP-опрос `/api/v1/runs/:id/progress`).

Следствие: «подключить другой фронтенд» = поменять **одну ссылку на образ** в `deployment/`,
а не менять бэкенд.

Локальная раскладка (именно её ожидает compose):

```
C:\Users\flitch\
  openload\              <- замороженный оригинал, только чтение
  openload-core\         <- продукт
  openload-ui-reflex\    <- UI
```

---

## 2. Что уже сделано (2026-09-24)

### 2.1 Порты: слой сценариев больше не знает про инфраструктуру

Было — `application/analytics` обращался к инфраструктуре шестью способами. Все шесть убраны:

| Было | Стало |
|---|---|
| `*infraexec.Registry` | `core/execution.RunnerLookup` |
| `*infraexec.RunContextManager` | `core/execution.RunController` |
| `*infraexec.ProgressRegistry` | `core/execution.ProgressSource` |
| `*infrafleet.Coordinator` | `core/fleet.Coordinator` + `core/fleet.RunHandle` |
| `infraexec.PreferredLatencyTimes(...)` | `core/execution.PreferredLatencyTimes(...)` |
| `seqpkg.Extractor{...}.ValidateRule()` | `core/execution.ValidateExtractorRule(...)` |

Последние два переехали потому, что это **чистые функции над доменными типами**, которые просто
лежали в пакете-адаптере:

* `PreferredLatencyTimes` кодирует правило «как каждый протокол измеряет задержку»
  (для WebSocket — message times, для HTTP — response times). Это доменное правило.
* `ValidateExtractorRule` — валидация доменного правила на этапе конфигурации.

`fleet.Coordinator.Distribute` теперь возвращает **порт** `core/fleet.RunHandle`, а не `*RunHandle`.
Это был единственный тип, который не мог удовлетворить интерфейсу (в Go нет ковариантного
возврата), поэтому его пришлось расширить.

**Результат, проверенный через `go list`:**

```
internal/application/analytics   -> core/analytics, core/dataset, core/execution, core/fleet
internal/application/dataset     -> только core
internal/application/project     -> только core
internal/application/scheduled   -> app/analytics, core
internal/application/sequence    -> только core
```

**Ни один сценарий не импортирует инфраструктуру.** Это и есть цель всей затеи: швы стали
настоящими, деталь можно заменить.

Изменений поведения нет: конкретные типы удовлетворяют портам структурно, поэтому `cmd/openload`
и все существующие тесты скомпилировались без правок.

### 2.2 `apimetrics` владеет своей таблицей

`persistence/postgres` импортировал `infrastructure/apimetrics` ровно по одной причине:
`AutoMigrate(APIRequestLog)` плюс индексы таблицы `api_request_logs`. Из-за этого CRUD-репозитории
зависели от телеметрии.

Теперь миграция живёт в `apimetrics.Migrate(db)`, а `cmd/openload` вызывает её сразу после схемных
миграций. **Порядок важен:** она должна пройти до того, как `NewCollector` запустит цикл очистки.

Следствие: коллектор можно убрать из деплоя, не ломая CRUD.

### 2.3 UI вынесен в отдельный репозиторий

* Извлечён через `git subtree split -P openload_front` → **102 коммита истории UI сохранены**,
  лишняя история не приехала. 119 файлов.
* Добавлено то, что раньше давал монорепозиторий, а отдельному репозиторию нужно явно:
  `Dockerfile` в корне, `Makefile`, `README.md`, `AGENTS.md`, `.dockerignore`, CI.
* Проверено автономно: `ruff check` — чисто, `ruff format --check` — чисто, **pytest 20/20**.
* Из `openload-core` удалены `openload_front/` и `deployment/Dockerfile.frontend`.

Перед выносом проверено: `Dockerfile.frontend` копировал **только** из `openload_front/`, а UI
не ссылался ни на что другое в монорепозитории. Поэтому вынос не мог ничего сломать.

### 2.4 Compose: какой UI запускать — это конфигурация, а не дерево исходников

```powershell
# локальная разработка: UI собирается из соседнего чекаута
docker compose -f deployment/docker-compose.yaml -f deployment/ui.reflex.yaml up -d --build

# опубликованный образ: UI_IMAGE выбирает, какой именно UI
docker compose -f deployment/docker-compose.yaml up -d
```

Проверено через `docker compose config`: контекст сборки UI разрешается в
`C:\Users\flitch\openload-ui-reflex`, контекст бэкенда и `BACKEND_URL` не изменились.

### 2.5 Документация и CI

* `docs/ARCHITECTURE.md` — карта на одну страницу: два репозитория, четыре вида кода, правило
  зависимостей, **полный список портов** и их реализаций, таблица «где что менять», путь прогона
  от `POST /api/v1/runs` до записи истории.
* `AGENTS.md` — рабочая короткая версия: таблица маршрутизации, команды, пять архитектурных
  правил и подводные камни, которые иначе переоткрываются поломками.
* `HANDOVER.md` — что сделано, что проверено, что осталось, факты про окружение.
* CI добавлен **в оба репозитория** (раньше не было ни в одном): `go build` / `go vet` / `go test`
  и `ruff` + `pytest`.

### 2.6 Проверено

| Проверка | Результат |
|---|---|
| `go build ./...` | чисто |
| `go vet ./...` | чисто |
| `go test ./...` | **все 39 пакетов проходят** |
| `docker compose config` (оба файла) | разрешается верно |
| UI: `ruff check`, `ruff format --check`, `pytest` | чисто, 20/20 |

---

## 3. Как устроен бэкенд: четыре вида кода

Организация по **роли в архитектуре**, а не по фреймворку. Зависимости идут только в одну сторону:

```
core     -> ничего
app      -> core
adapters -> core, platform
cmd      -> всё            <- единственное место, где всё собирается
```

| Вид | Текущий путь | Что здесь лежит | Правило |
|---|---|---|---|
| **core** — словарь продукта | `core/**` | сущности, sentinel-ошибки и **порты** (интерфейсы) | импортирует только стандартную библиотеку и другие `core` |
| **app** — сценарии | `app/**` | оркестрация: знает порядок шагов, не знает как выполняется I/O | импортирует только `core`, **никогда** `adapters` |
| **adapters** — реализации | `adapters/**`, `.../internal/delivery/**` | репозитории postgres/clickhouse, раннеры протоколов, координатор флота, архиватор S3, HTTP API, планировщик | может импортировать `core` и `platform` |
| **platform** — общий набор | `platform/config/**`, `platform/**`, `.../internal/database/**` | конфиг, логирование, подключение к БД, утилиты | используется адаптерами и `cmd` |

`cmd/openload/main.go` — **точка сборки** и оглавление продукта: единственный файл, которому
разрешено создавать конкретные реализации. Именно это делает остальное заменяемым.

**Правило-тест:** если замена компонента требует правок не только в `cmd/openload` и не только
добавления одной папки-адаптера, значит шов сделан неправильно.

---

## 4. Порты — полный список

**Имена путей в таблице — целевые** (после переименования из §5.1). Сейчас это
`core/...`, `.../application/...`, `.../infrastructure/...`.

Если держать в голове этот список — понятны все швы бэкенда.

| Порт | Где объявлен | Реализации сегодня |
|---|---|---|
| `Runner` — выполняет план для одного протокола | `core/execution` (`runner.go`) | http, grpc, websocket, sequence, composite |
| `RunnerLookup` — протокол → `Runner` | `core/execution` (`ports.go`) | `infrastructure/execution.Registry` |
| `RunController` — живые прогоны и их отмена | `core/execution` (`ports.go`) | `infrastructure/execution.RunContextManager` |
| `ProgressSource` — чтение живого прогресса | `core/execution` (`ports.go`) | `infrastructure/execution.ProgressRegistry` |
| `SnapshotProvider` — состояние одного прогона | `core/execution` (`snapshot.go`) | каждый раннер через progress registry |
| `Repository` / `TimeSeriesRepository` — прогоны и история | `core/analytics` (`repository.go`) | postgres / clickhouse |
| `RunArchiver` — архив в объектное хранилище | `core/analytics` (`archiver.go`) | S3 и `NoopArchiver`, когда S3 не настроен |
| `Repository` — CRUD по ресурсам | `core/{dataset,project,scheduled,sequence}/repository.go` | postgres |
| `ShardRepository` — записи по шардам | `core/fleet` (`shard_record.go`) | postgres |
| `Coordinator` — раскладывает прогон по воркерам | `core/fleet` (`coordinator.go`) | `infrastructure/fleet.Coordinator` |
| `RunHandle` — взгляд мастера на распределённый прогон | `core/fleet` (`coordinator.go`) | `infrastructure/fleet` |

**Лучший пример работающего шаблона — `RunArchiver`:** один интерфейс, две реализации, выбор на
старте по наличию S3-креденшелов. Ровно так же должен выглядеть любой будущий «плагин».

Второй пример — `Registry` раннеров. Его же комментарий:

```go
// Registry maps protocol names to Runner implementations.
// Add a new protocol by registering it: registry.Register("graphql", &GraphQLRunner{})
```

То есть добавить GraphQL сегодня = один пакет + одна строка в `cmd/openload`. Это правильная форма;
задача была распространить её на остальные швы.

---

## 5. Что осталось

### 5.1 Переименовать дерево — ✅ сделано

Было — верхний уровень говорил, **какому паттерну** следует пакет, а не **что делает продукт**:

```
internal/domain/  internal/application/  internal/infrastructure/  internal/delivery/
```

Цель:

```
core/  app/  adapters/  platform/  cmd/openload/     (+ go.mod и Makefile в корне)
```

Скрипт остаётся в репозитории как запись того, как это делалось: `scripts/rename-tree.ps1`
(dry-run по умолчанию; `-Apply` выполняет переименование и затем запускает `go build` / `go vet` /
`go test`).

Выполнено: менялись **только** расположение каталогов и строки импортов — ни идентификаторы, ни
имена пакетов, ни тела функций. 114 Go-файлов получили новые импорты; git показывает это как
переименования (проверять через `git log -M`).

Заодно убрано:

* `openload_back/main` — скомпилированный бинарь, случайно попавший в git (сборка идёт в `bin/`);
* `openload_back/.gitignore` — дубликат Go-раздела корневого `.gitignore`;
* `openload_back/README.md` — заменён корневым `README.md` и `docs/ARCHITECTURE.md`;
* `.github/instructions/python.instructions.md` — правило для Python-кода, которого здесь больше нет.

Проверено: `go vet` чисто, **все 36 пакетов проходят**.

**Что осталось от переименования:**

* **k8s-манифесты всё ещё собирают из замороженного монорепозитория**:
  `deployment/kubectl-{deploy,fleet}.yaml` клонируют `performance-studio/openload` и собирают
  `openload_back/cmd/main` — потому что в том репозитории раскладка не менялась. Перенаправить на
  `openload-core` + `./cmd/openload` (и на `openload-ui-reflex` для шага с UI) после мержа этой
  ветки в `main`.
* `AGENTS.md` теперь **отслеживается git**. Раньше он молча игнорировался правилом в `.gitignore`,
  то есть в репозитории его не было — при том что это ключевой документ для агентов.
* Каталог `internal/` исчез: Go больше не запрещает внешним модулям импортировать эти пакеты.
  Для приложения это неважно, для будущей библиотеки — важно.

### 5.2 Задокументировать 8 эндпоинтов внутреннего fleet API

Внутренний control plane на порту `:9090` не задокументирован вообще. Типы полезной нагрузки —
в `core/fleet/fleet.go` и `core/execution/snapshot.go`. Это единственный контракт без схемы,
и именно по нему пройдёт граница, если движок когда-нибудь станет отдельным сервисом.

### 5.3 Скрипты-предохранители

Правила записаны в `AGENTS.md`, но ничем не проверяются автоматически:

* `check-layering` — `core` не импортирует ничего, `app` — только `core`,
  `adapters` — `core` + `platform`, `cmd` — всё. Ловит появление запрещённого ребра.
* `check-ports` — каждый адаптер собирается только в `cmd/`; нет `init()`-магии и синглтонов.
* `~~Утвердить имена каталогов и переименовать дерево~~ — ✅ сделано.
2. Перенаправить k8s-манифесты на новые репозитории.
3. Задокументировать 8 эндпоинтов внутреннего fleet API.
4. Скрипты-предохранители (`check-layering`, `check-ports`, `check-contract-drift`).
5. Сгенерировать Python-модели UI из `openapi.yaml`.
6. Схлопнуть четыре compose-файла
Сейчас Pydantic-модели UI вручную повторяют DTO бэкенда — последний источник расхождений между
репозиториями.

### 5.5 Схлопнуть четыре compose-файла

`docker-compose.yaml`, `.override`, `.prod`, `deployment/docker-compose.yaml` дублируют друг друга.
Поменялся только сервис фронтенда; остальную дубликацию стоит свести к одному базовому файлу плюс
явные override-файлы.

### 5.6 Порядок работ

1. Утвердить имена каталогов → `scripts/rename-tree.ps1 -Apply`.
2. Задокументировать fleet API.
3. Скрипты-предохранители.
4. Сгенерировать модели UI из контракта.
5. Схлопнуть compose-файлы.

---

## 6. Как запускать и проверять

Бэкенд (из ``; после §5.1 — из корня репозитория):

| Задача | Команда |
|---|---|
| сборка | `go build ./...` |
| тесты | `go test ./...` (полный прогон ~2 минуты) |
| линт | `go vet ./...` |
| мастер | `go run ./cmd/openload` |
| воркер | `OPENLOAD_ROLE=worker go run ./cmd/openload` |

UI (из `openload-ui-reflex/`):

| Задача | Команда |
|---|---|
| установка | `pip install -r requirements-dev.txt` |
| тесты | `pytest -q` |
| линт | `ruff check .` и `ruff format --check .` |
| запуск | `BACKEND_URL=http://localhost:8182 reflex run` |

Что **нельзя** ломать при правках:

* `internal/application/**` не должен импортировать `internal/infrastructure/**`;
* конкретные реализации создаются только в `cmd/openload/main.go`;
* `apimetrics` владеет таблицей `api_request_logs`, остальные про неё не знают.

---

## 7. Что не трогал

| | |
|---|---|
| `performance-studio/openload` | ничего не закоммичено, не создано веток, тегов и stash — **до этого коммита**. Изменённый HEAD и рабочее дерево фиксируются отдельно, см. `git log -1` |
| Функциональность | изменения поведения нет: это рефакторинг швов и вынос UI |
| 4 compose-файла | дублирование не тронуто, изменён только сервис фронтенда |
| `graphify-out/` | граф знаний живёт только в замороженном оригинале; в новых репозиториях его нет, пока не будет построен (`/graphify`) |

---

## 8. Что нужно решить

1. **Имена каталогов** — `core` / `app` / `adapters` / `platform` или другие? От этого зависит
   запуск §5.1.
2. **Куда мержить** `refactor/pluggable-architecture` в `openload-core`: в `main` как есть
   (`main` = замороженная база, поэтому diff покажет всё преобразование целиком) или сначала
   посмотреть PR.
3. **Порог по времени на fleet API** — документировать сейчас или после переименования.

---

## 9. Факты про окружение

* `gh` лежит в `F:\gh.exe` — он **не на `PATH`**, поэтому вызывать нужно полным путём.
  Авторизован как `hctilf` (scopes: `repo`, `workflow`, `read:org`, `gist`).
* Git-идентичность выставлена **локально в каждом новом репозитории**, не глобально:
  `hctilf` / `38535950+hctilf@users.noreply.github.com`.
* `git-filter-repo` не установлен; использован `git subtree split` (входит в git).
* В обоих новых репозиториях оригинал подключён как remote `upstream`, у которого **push URL
  отключён** (`DISABLED-do-not-push`). Случайный push в замороженный репозиторий невозможен.
* Все Go-файлы — **CRLF**, поэтому `gofmt -l` показывает всё дерево, и `gofmt -w` запускать
  нельзя. Линт — `go vet`.
* GORM не вставляет `_` перед цифрой: `Errors4xx` → `errors4xx`, а не `errors_4xx`.
* Локально нет C-тулчейна → `go test -race` не запускается.
* Образ UI собирается на Python 3.14, локальная разработка — на 3.11. Известное расхождение.
