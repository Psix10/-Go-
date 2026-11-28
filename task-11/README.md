# Task 10. Параллельный импорт транзакций

Учебный проект по Go: Gateway принимает HTTP-запросы и вызывает
Ledger через сервисный интерфейс. Ledger сохраняет данные
в PostgreSQL и использует Redis для кэширования отчётов.

## Возможности

- Одиночное создание транзакций и настройка бюджетов категорий.
- Пакетный импорт транзакций через worker-pool.
- Частичный успех импорта с ошибками по исходным индексам.
- Синхронизация AddTransaction и SetBudget по категориям
  внутри одного экземпляра сервиса Ledger.
- Отмена операций через context.Context.
- Таймаут API-запросов — 2 секунды.
- Конкурентный расчёт отчёта по категориям.
- Heartbeat расчёта отчёта с интервалом 400 мс.
- Кэширование отчёта в Redis с TTL 30 секунд.

## Структура

- gateway — HTTP-маршруты, DTO и обработчики.
- ledger/service — публичный сервисный интерфейс и типы.
- ledger/internal/service — бизнес-логика и worker-pool.
- ledger/internal/repository — PostgreSQL и Redis.
- ledger/migrations — SQL-миграции goose.
- compose.yaml — PostgreSQL и Redis для локального запуска.

## Локальная инфраструктура

Команды выполняются в PowerShell из корня task-10.
Docker Desktop должен быть запущен.

```powershell
docker compose -p task-10 -f .\compose.yaml up -d --wait --wait-timeout 120
docker compose -p task-10 -f .\compose.yaml ps
```

Подключения:

- PostgreSQL: 127.0.0.1:5444.
- Пользователь и пароль PostgreSQL: postgres / postgres.
- Основная база: cashapp.
- Redis: 127.0.0.1:6380, без пароля.

Реквизиты предназначены только для локальной учебной среды.

Явное имя проекта task-10 отделяет контейнеры, сеть и именованный
том PostgreSQL от других Compose-проектов. Опубликованные порты
5444 и 6380 должны быть свободны.

## Подготовка баз

Для миграций используется установленный CLI goose.
Основная база cashapp создаётся при первой инициализации
PostgreSQL из compose.yaml.

Две тестовые базы создаются один раз:

```powershell
docker compose -p task-10 -f .\compose.yaml exec -T postgres `
    psql -X -U postgres -d postgres -v ON_ERROR_STOP=1 `
    -c "CREATE DATABASE cashapp_ledger_test;"

docker compose -p task-10 -f .\compose.yaml exec -T postgres `
    psql -X -U postgres -d postgres -v ON_ERROR_STOP=1 `
    -c "CREATE DATABASE cashapp_api_test;"
```

Если базы уже существуют, повторно создавать их не нужно.

Применение миграций ко всем трём базам:

```powershell
& {
    $databases = @(
        "cashapp",
        "cashapp_ledger_test",
        "cashapp_api_test"
    )

    foreach ($database in $databases) {
        $dsn = "postgres://postgres:postgres@127.0.0.1:5444/${database}?sslmode=disable"

        goose -dir .\ledger\migrations postgres $dsn up

        if ($LASTEXITCODE -ne 0) {
            throw "Migration failed for database: $database"
        }
    }
}
```

Gateway и тестовые скрипты не применяют миграции автоматически.

## Запуск Gateway

Из корня task-10:

```powershell
Set-Location .\gateway

$env:GOWORK = "off"
$env:DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5444/cashapp?sslmode=disable"
$env:REDIS_ADDR = "127.0.0.1:6380"
$env:REDIS_DB = "0"
$env:REDIS_PASSWORD = ""

go run .
```

Gateway слушает http://localhost:8080.

## API

| Метод | Маршрут | Назначение |
|---|---|---|
| POST | /api/budgets | Установка бюджета категории |
| GET | /api/budgets | Список бюджетов |
| POST | /api/transactions | Создание одной транзакции |
| GET | /api/transactions | Список транзакций |
| POST | /api/transactions/bulk | Пакетный импорт |
| GET | /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD | Отчёт за период |

## Пакетный импорт

```http
POST /api/transactions/bulk?workers=4
Content-Type: application/json
```

Тело запроса — один JSON-массив:

```json
[
  {
    "amount": 100,
    "category": "food",
    "description": "purchase",
    "date": "2043-01-15"
  },
  {
    "amount": 200,
    "category": "food",
    "date": "bad-date"
  }
]
```

Параметр workers:

- необязательный;
- по умолчанию — 4;
- допустимые значения — от 1 до 32;
- должен быть указан не более одного раза;
- фактическое число workers не превышает число элементов.

Пустой массив допустим и возвращает нулевые счётчики
с пустым массивом errors.

### Успех и ошибки отдельных элементов

Если импорт завершён без общей отмены, HTTP-статус — 200,
в том числе при наличии отклонённых элементов.

Для примера выше при успешном сохранении первой транзакции:

```json
{
  "accepted": 1,
  "rejected": 1,
  "errors": [
    {
      "index": 1,
      "error": "invalid date \"bad-date\", expected format YYYY-MM-DD"
    }
  ]
}
```

- accepted — число успешно обработанных транзакций.
- rejected — число обработанных транзакций с ошибкой.
- index — позиция в исходном массиве, начиная с 0.
- errors отсортирован по index, а не по порядку завершения workers.

Каждый элемент обрабатывается независимо. Ошибка одного элемента
не откатывает уже сохранённые транзакции.

Проверка даты, суммы и бизнес-правил выполняется для отдельных
элементов. Превышение бюджета категории также попадает в errors.

При конкуренции за оставшийся бюджет порядок принятия элементов
не гарантирован. Исходные индексы ошибок при этом сохраняются.

### Ошибки всего запроса

HTTP 400 возвращается до вызова импорта при следующих ошибках:

- некорректный JSON;
- тело не является массивом либо равно null;
- тип поля несовместим с DTO, например amount содержит строку;
- после массива есть дополнительное JSON-значение или мусор;
- параметр workers некорректен или указан несколько раз.

Формат:

```json
{
  "error": "описание ошибки"
}
```

### Отмена и таймаут

Middleware задаёт общий таймаут API-запроса — 2 секунды.
Контекст передаётся в Ledger и SQL-операции.

При отмене прекращается выдача новых заданий. Сервис ожидает
завершения workers и сборщика результатов, затем возвращает
доступную частичную сводку.

Обработчик bulk-импорта формирует HTTP 504:

```json
{
  "error": "request canceled or timed out",
  "summary": {
    "accepted": 1,
    "rejected": 0,
    "errors": []
  }
}
```

Необработанные из-за отмены элементы не считаются автоматически
отклонёнными. Поэтому при отмене accepted + rejected может быть
меньше длины входного массива.

Уже принятые транзакции не откатываются. Если клиент разорвал
соединение, он может не получить ответ с частичной сводкой.

Повторная отправка запроса не обеспечивает защиту от дубликатов:
отдельного ключа идемпотентности в bulk API нет.

## Синхронизация бюджета

AddTransaction и SetBudget используют общую блокировку категории
внутри одного экземпляра Ledger. Ожидание блокировки учитывает
отмену контекста.

Операции одной категории синхронизированы, а разные категории
могут обрабатываться параллельно.

Эта блокировка не является распределённой: она сама по себе
не защищает бюджет между несколькими экземплярами приложения
или при прямой записи в PostgreSQL.

## Отчёт и Redis

```http
GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD
```

Параметры from и to обязательны; from не должен быть позже to.
Некорректный период приводит к HTTP 400.

При отсутствии кэша для каждой категории запускается отдельная
горутина расчёта. Завершение ожидается через sync.WaitGroup.

Heartbeat пишет сообщение о расчёте раз в 400 мс и завершается
при окончании расчёта или отмене.

Ключ Redis:

```text
report:summary:<from>:<to>
```

TTL — 30 секунд. В логах используются сообщения MISS, HIT и SET.
Наличие кэшированного результата следует учитывать при проверке
отчёта сразу после записи новых транзакций.

## Автоматические проверки

Команды выполняются из корня task-10.

### Обычные тесты, vet и сборка

```powershell
.\ledger\test.ps1
.\gateway\test.ps1
```

### Интеграционные проверки

PostgreSQL и Redis должны быть запущены, миграции применены.

Тесты очищают данные выделенных тестовых баз.
Не указывайте cashapp в тестовых переменных.

```powershell
$env:LEDGER_TEST_DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5444/cashapp_ledger_test?sslmode=disable"
$env:API_TEST_DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5444/cashapp_api_test?sslmode=disable"

$env:TEST_REDIS_ADDR = "127.0.0.1:6380"
$env:TEST_REDIS_PASSWORD = ""

.\ledger\test.ps1 -Integration
.\gateway\test.ps1 -Integration
```

Скрипты запускаются последовательно. После ошибки одного скрипта
необходимо остановиться и устранить её.

Тестовые фабрики используют Redis DB 15.
Ручной запуск Gateway в примере использует Redis DB 0.

Интеграционные тесты имеют директиву:

```go
//go:build integration
```

Она расположена перед package и отделена от него пустой строкой.

### Race detector на Windows

В проверенном окружении установлен GCC из MSYS2 UCRT64.
Настройки ниже действуют только в текущем окне PowerShell:

```powershell
$env:Path = "C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = "1"
$env:CC = "gcc"
$env:GOWORK = "off"

gcc --print-file-name libsynchronization.a
```

Проверка GCC должна вывести полный путь к библиотеке.

Из корня task-10, последовательно:

```powershell
Push-Location .\ledger
try {
    go test -race ./... -count=1 -timeout=120s
}
finally {
    Pop-Location
}

Push-Location .\gateway
try {
    go test -race ./... -count=1 -timeout=120s
}
finally {
    Pop-Location
}
```

### Повторные bulk-интеграционные тесты

Нужны подготовленная тестовая инфраструктура, переменные
интеграционных тестов и настроенный race detector.

```powershell
Push-Location .\gateway
try {
    go test -race -tags=integration ./internal/api `
        -run '^TestBulkIntegration' `
        -count=10 -parallel=1 -v -timeout=120s
}
finally {
    Pop-Location
}
```

## Подтверждённые проверки Task 10

- Обычные тесты Ledger и Gateway.
- go vet и сборка обоих модулей.
- Обычные тесты обоих модулей с -race.
- Интеграционные скрипты Ledger и Gateway.
- HTTP-тесты bulk: частичный успех, неправильный запрос,
  параметры workers, таймаут с частичной сводкой.
- Bulk-интеграция с PostgreSQL: частичный успех и общий бюджет
  одной категории при нескольких workers.
- Каждый из двух bulk-интеграционных сценариев прошёл
  по 10 запусков с -race без предупреждений о гонках.

Тест таймаута bulk-обработчика использует заглушку сервиса.
Отмена worker-pool отдельно проверяется сервисными тестами.
Реальный bulk-таймаут при ожидании PostgreSQL в перечисленных
новых bulk-интеграционных сценариях не проверялся.

## Остановка инфраструктуры

Из корня task-10:

```powershell
docker compose -p task-10 -f .\compose.yaml stop
```

Команда останавливает сервисы проекта, сохраняя данные.
Не используйте down -v, если нужно сохранить том PostgreSQL.

## Docker Compose: Gateway + PostgreSQL

Стенд состоит из `db` (PostgreSQL 17), `redis` и `gateway`. Gateway собирается из `gateway/Dockerfile` (multi-stage, `golang:1.27-alpine` -> `alpine:latest`) с корнем репозитория как контекстом, потому что `gateway/go.mod` подключает локальный модуль `../ledger`. `ledger/Dockerfile` проверяет сборку библиотеки и в compose пока не запускается.

Redis нужен потому, что Ledger проверяет его при старте.

### Запуск

1. Запустить базы и дождаться `healthy`:

```powershell
docker compose up -d db redis
docker compose ps
```

2. Применить миграции Goose через проброшенный порт 5444:

```powershell
goose -dir ./ledger/migrations postgres "postgres://postgres:postgres@127.0.0.1:5444/cashapp?sslmode=disable" up
```

3. Запустить Gateway:

```powershell
docker compose up -d --build gateway
docker compose ps
```

Внутри compose-сети Gateway подключается по `DATABASE_URL=postgres://postgres:postgres@db:5432/cashapp?sslmode=disable` и `REDIS_ADDR=redis:6379`.

### Проверка

```powershell
Invoke-RestMethod http://localhost:8080/ping
.\smoke-docker.ps1
```

Скрипт вызывает `/ping`, `/api/budgets`, `/api/transactions`, `/api/reports/summary` и `/api/transactions/bulk`. Healthcheck Gateway обращается к `/ping` каждые 10 секунд, статус виден в `docker compose ps`.

### Отдельные образы

```powershell
docker build -f gateway/Dockerfile -t cashcraft-gateway .
docker build -t cashcraft-ledger ./ledger
```

### Остановка

```powershell
docker compose down      # данные PostgreSQL сохраняются в volume
docker compose down -v   # вместе с данными
```