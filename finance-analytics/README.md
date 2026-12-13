# Finance Analytics

Учебный проект на Go: HTTP Gateway с JWT-авторизацией, отдельный Ledger,
PostgreSQL для хранения данных и Redis для кеширования отчётов и списка бюджетов.

## Архитектура

```text
HTTP-клиент → Gateway → gRPC → Ledger → PostgreSQL
                                  └→ Redis
```

Gateway обрабатывает HTTP и авторизацию. Ledger реализует бюджеты,
транзакции, CSV-импорт и конкурентный расчёт отчётов.

JWT защищает доступ к API, но данные пользователей сейчас не разделяются:
интерфейс Ledger не принимает идентификатор пользователя.

## Настройка

Нужны Docker Desktop с Linux Engine и Docker Compose.
Для локальных Go-команд нужен Go. Проверки выполнены на Go 1.27.1.

Все команды выполняются из корня finance-analytics в PowerShell.

Если .env отсутствует:

```powershell
if (-not (Test-Path .env)) {
    Copy-Item .env.example .env
}
```

Заполните .env локальными значениями:

- POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB;
- DOCKER_DATABASE_URL — PostgreSQL URL для контейнерной сети:
  хост postgres, порт 5432, согласованные пользователь, пароль и база;
- DOCKER_JWT_SECRET — секрет, соответствующий проверкам конфигурации Gateway.

Не публикуйте .env, реальные секреты и токены.
Специальные символы реквизитов в URL должны быть корректно закодированы.

## Запуск приложения

```powershell
docker compose -f compose.yaml config --quiet
docker compose -f compose.yaml build migrate-ledger
docker compose -f compose.yaml up --build -d
docker compose -f compose.yaml ps
curl.exe -i http://127.0.0.1:8080/ping
```

Если команда завершилась ошибкой, устраните её до следующего шага.

Миграционный образ сначала собирается явно: его используют оба сервиса
миграций и тестовый Dockerfile.

Адреса по умолчанию:

| Сервис | Адрес |
|---|---|
| Gateway | http://127.0.0.1:8080 |
| PostgreSQL на хосте | 127.0.0.1:5445 |
| Redis на хосте | 127.0.0.1:6381 |
| Ledger внутри Compose-сети | ledger:50051 |

Порты PostgreSQL и Redis изменяются через POSTGRES_PORT и REDIS_PORT.
Регистрация в текущем учебном Compose включена.

Миграции Ledger используют таблицу goose_db_version,
миграции Auth — auth_goose_db_version.

Логи и остановка:

```powershell
docker compose -f compose.yaml logs --tail=100 gateway ledger
docker compose -f compose.yaml down
```

Не используйте down -v, если нужно сохранить данные PostgreSQL.

## API

| Метод | Маршрут |
|---|---|
| GET | /ping |
| POST | /api/auth/register |
| POST | /api/auth/login |
| GET / POST | /api/budgets |
| GET / POST | /api/transactions |
| GET | /api/transactions/export.csv |
| POST | /api/transactions/import.csv |
| GET | /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD |

Защищённые маршруты требуют заголовок Authorization: Bearer <JWT>.

## Отчёты, кеш и отмена

Расчёт отчёта выполняется конкурентно по категориям с ожиданием
через sync.WaitGroup. Контекст передаётся в SQL-операции.
Heartbeat расчёта использует интервал 400 мс.

Формат ключа:

```text
report:summary:v3:<generation>:<from>:<to>
```

TTL отчёта — 30 секунд.
Счётчик report:summary:generation не должен истекать.
Изменение данных инвалидирует кеш увеличением поколения.
Старые ключи могут сохраняться до истечения собственного TTL.

В логах доступны MISS, HIT, SET и смена поколения.

Обычный таймаут API — 2 секунды, импорта CSV — 15 секунд.
Отмена кооперативная. После разрыва клиентского соединения
доставка ответа клиенту не гарантируется.

## CSV

Подробный контракт: [docs/csv-import.md](docs/csv-import.md).

Тело запроса — CSV, не multipart. Кодировка UTF-8.
Лимиты: 2 МиБ и 1000 записей данных.

Структура файла проверяется до первой записи.
Ошибки отдельных записей могут приводить к частичному успеху.
Уже созданные транзакции при последующей ошибке не откатываются.
Дедупликации повторного импорта нет.

При 500/504 частичная сводка доступна только если Gateway получил
её от Ledger. Отсутствие сводки не означает отсутствие записей.
Не повторяйте весь импорт вслепую: сначала проверьте фактические данные.

## Автоматические тесты

Тестовое окружение отделено от приложения и ручного стенда приёмки.

```powershell
docker compose -f compose.yaml build migrate-ledger
docker compose -p finance-analytics-autotests -f compose.tests.yaml build tests
docker compose -p finance-analytics-autotests -f compose.tests.yaml run --rm tests
```

Штатный запуск подготавливает схемы и последовательно выполняет
в обоих модулях:

```text
go test -tags=integration -count=1 -p=1 -parallel=1 -timeout=300s ./...
```

После успешной подготовки тестовых БД:

```powershell
docker compose -p finance-analytics-autotests -f compose.tests.yaml run --rm tests /bin/sh -ec 'cd /src/ledger && go test -race -tags=integration -count=1 -p=1 -parallel=1 -timeout=600s ./...'
docker compose -p finance-analytics-autotests -f compose.tests.yaml run --rm tests /bin/sh -ec 'cd /src/gateway && go test -race -tags=integration -count=1 -p=1 -parallel=1 -timeout=600s ./...'
```

Статический анализ с установленным Go:

```powershell
Push-Location ledger
try { go vet ./... } finally { Pop-Location }

Push-Location gateway
try { go vet ./... } finally { Pop-Location }
```

### Безопасность тестовых данных

- Базы: cashapp_ledger_test и cashapp_api_test.
- Redis DB: 15 в отдельном тестовом Redis.
- Тестовый Compose не публикует порты PostgreSQL и Redis.
- Помощники очищают expenses и budgets до и после тестов.
- Не указывайте рабочую базу и не запускайте наборы одновременно
  на одной тестовой БД.
- init.sql создаёт базы при первичной инициализации тома PostgreSQL.

Защищённый CSV integration-тест использует настоящий gRPC через bufconn
в одном процессе. Раздельные процессы проверяются контейнерной приёмкой.

## Результаты и оставшиеся пункты

[Отчёт приёмки](docs/acceptance.md).
[Инструкция Google Sheets](integrations/README.md).

12 декабря 2026 года подтверждены:

- go vet и обычные тесты обоих модулей;
- полный набор тестов с тегом integration;
- полный набор с integration и -race, код завершения 0;
- покрытие statements: Ledger — 70,0%, Gateway — 73,0%;
- специализированная валидация OpenAPI 3.0.3;
- реальная демонстрация Google Sheets: бюджет 1000, расход 100,
  отчёт с остатком 900 и использованием 10%, отказ расхода 950
  с HTTP 409 без изменения отчёта.

Полное покрытие собрано с -coverpkg=./... отдельно для каждого модуля.
Профили и текстовые сводки включены в репозиторий:
[результаты покрытия](docs/evidence/coverage/README.md).
Исходные локальные копии сохранены в output.
Проценты покрытия не являются процентом готовности проекта.

Исходники Apps Script находятся в integrations:
Code.gs, Login.html и appsscript.json.

Остаются: сверка с исходными критериями, проверка сдаваемых файлов
на реальные секреты, подготовка доступа проверяющему к демонстрации
и окончательная проверка публикации.
Доступность публичного адреса после демонстрации не гарантируется.

## Redis / NoSQL

Реализация кешей, переменные окружения, TTL, инвалидация,
проверки и ограничения описаны в [docs/nosql.md](docs/nosql.md).

Кеш отчёта — 30 секунд, кеш списка бюджетов — 20 секунд.
Тестовый ключ budgets:all очищается адресно до и после тестов
в Redis DB 15 отдельного тестового окружения.


## Документация HTTP API

Спецификация OpenAPI 3.0: [docs/openapi.yaml](docs/openapi.yaml).

Файл можно открыть в Swagger Editor или другом просмотрщике OpenAPI.

Локальный адрес Gateway: http://localhost:8080.
Для публичного запуска используйте актуальный HTTPS-адрес развёртывания.

Прикладные эндпоинты требуют заголовок:
Authorization: Bearer <JWT>

Получение токена: POST /api/auth/login.
Регистрация: POST /api/auth/register — доступность зависит от конфигурации.
GET /ping доступен без авторизации и проверяет только доступность Gateway.

Auth реализован внутри Gateway; Ledger работает отдельным gRPC-сервисом.

## Проверка Google Sheets преподавателем

В [инструкции Google Sheets](integrations/README.md) описаны два варианта:
использование готового демонстрационного стенда и самостоятельный запуск.

Локальная проверка HTTP API не требует публичного туннеля.
Для текущей интеграции Google Apps Script нужен публичный HTTPS-адрес
Gateway. ngrok не обязателен: можно использовать другой HTTPS-туннель
или собственный сервер с HTTPS.

13 декабря 2026 года после исправления обработки запросов через бесплатный
ngrok подтверждено повторное обновление отчёта из Google Таблицы:
total 100, budget 1000, remaining 900, budgetUsedPercent 10.
В этой проверке бюджеты и транзакции повторно не отправлялись.

Доступность демонстрационного адреса зависит от работающего приложения
и, при использовании туннеля, процесса туннеля.
Постоянная доступность демонстрационного стенда не гарантируется.
