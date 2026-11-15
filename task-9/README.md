# Task 9. Конкурентный отчёт и отмена запросов

Учебный проект по Go: Gateway обрабатывает HTTP-запросы и вызывает
Ledger через сервисный интерфейс. Ledger работает с PostgreSQL
и использует Redis для кэширования отчёта.

## Возможности

- Таймаут контекста для всех API-маршрутов.
- Сводка расходов по категориям за заданный период.
- Отдельная горутина расчёта для каждой категории.
- Ожидание рабочих горутин через sync.WaitGroup.
- Передача context.Context в SQL-операции.
- Heartbeat расчёта с интервалом 400 мс.
- Кэш отчёта в Redis с TTL 30 секунд.

## Запуск Gateway в PowerShell

Команды выполняются из корня task-9.
PostgreSQL и Redis должны быть запущены, миграции применены.

В использованном локальном окружении:
- PostgreSQL: 127.0.0.1:5444, база cashapp.
- Redis: 127.0.0.1:6380.

```powershell
cd .\gateway

$env:GOWORK = "off"
$env:DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5444/cashapp?sslmode=disable"
$env:REDIS_ADDR = "127.0.0.1:6380"
$env:REDIS_DB = "0"
$env:REDIS_PASSWORD = ""

go run .
```

Gateway слушает http://localhost:8080.
Указанные реквизиты предназначены для локальной учебной среды.

## API отчёта

```http
GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD
```

Параметры from и to обязательны. Дата from не должна быть позже to.

Пример запроса:

```powershell
curl.exe -i "http://localhost:8080/api/reports/summary?from=2042-02-01&to=2042-02-28"
```

Пример успешного ответа HTTP 200 для тестовых расходов
100 и 50 на питание, 200 на транспорт:

```json
{
  "from": "2042-02-01",
  "to": "2042-02-28",
  "total": 350,
  "categories": [
    {"category": "hw9-food-19e5fbc8", "amount": 150},
    {"category": "hw9-transport-19e5fbc8", "amount": 200}
  ]
}
```

Конкретные категории и суммы зависят от данных PostgreSQL
и актуального кэшированного результата.

Некорректные или отсутствующие даты, а также обратный порядок
интервала приводят к HTTP 400 с JSON-описанием ошибки.

## Таймауты запросов

Значение по умолчанию — 2 секунды.

Настройка находится в gateway/internal/api/timeout.go:

```go
const DefaultRequestTimeout = 2 * time.Second
```

После изменения константы нужно перезапустить Gateway.

Middleware RequestTimeout оборачивает все API-маршруты,
создаёт context.WithTimeout и передаёт контекст обработчику
через r.WithContext(ctx).

Обработчики передают контекст в Ledger, а репозитории используют
QueryContext, QueryRowContext и ExecContext.

Выбранный код ответа для ошибок отмены и дедлайна — HTTP 504:

```json
{"error":"request canceled or timed out"}
```

Если клиент уже разорвал соединение, получить этот ответ он не сможет.

Отмена кооперативная: middleware задаёт дедлайн, а обработчики,
сервис и SQL-операции должны реагировать на контекст.

## Конкурентный расчёт и heartbeat

При отсутствии кэша Ledger получает список категорий за период.
Для каждой категории запускается отдельная горутина расчёта суммы.

Результаты записываются в разные элементы заранее созданного среза.
После sync.WaitGroup.Wait они собираются в итоговый отчёт.

Фоновая горутина с time.Ticker раз в 400 мс пишет сообщение
о выполнении расчёта. При завершении или отмене тикер останавливается.
Перед выходом из расчёта ожидается завершение heartbeat.

## Кэширование

Ключ Redis:

```text
report:summary:<from>:<to>
```

TTL — 30 секунд. В логах используются сообщения MISS, HIT и SET.
Отменённый расчёт не должен заполнять кэш.

## Выполненные ручные проверки

- Успешный отчёт: HTTP 200, сумма 350, две категории.
- Ожидание заблокированной таблицы при таймауте 2 секунды:
  HTTP 504 и context deadline exceeded.
- Клиентская отмена через curl --max-time 1:
  context canceled примерно через секунду.
- Временный таймаут 50 * time.Millisecond:
  HTTP 504 примерно через 52 мс, heartbeat остановлен.
- После ROLLBACK успешный расчёт восстановлен.
- После проверки константа возвращена на 2 * time.Second.

Для воспроизводимой задержки использовалась блокировка expenses
в отдельной транзакции PostgreSQL. Эти HTTP-сценарии проверяли
отмену при ожидании SQL до запуска расчётов отдельных категорий.

## Автоматические проверки таймаута

Из каталога gateway:

```powershell
$env:GOWORK = "off"

go test ./internal/api -run '^(TestRequestTimeoutSuccess|TestRequestTimeoutDeadline|TestRequestTimeoutParentCanceled|TestWriteServiceErrorCanceled)$' -count=1 -v -timeout=30s
```

Проверяются передача дедлайна, успешное выполнение,
истечение таймаута, заранее отменённый контекст
и преобразование context.Canceled в HTTP 504.

## Полная проверка проекта

Команды выполняются из корня task-9 в PowerShell.
PostgreSQL и Redis должны быть запущены, миграции применены
к отдельным тестовым базам cashapp_ledger_test и cashapp_api_test.

Тесты могут очищать данные тестовых баз. Не указывайте рабочую
базу cashapp в тестовых переменных.

```powershell
$env:LEDGER_TEST_DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5444/cashapp_ledger_test?sslmode=disable"
$env:API_TEST_DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:5444/cashapp_api_test?sslmode=disable"
$env:TEST_REDIS_ADDR = "127.0.0.1:6380"
$env:TEST_REDIS_PASSWORD = ""

.\ledger\test.ps1 -Integration
.\gateway\test.ps1 -Integration
```

Скрипты запускаются последовательно. Тестовые фабрики используют
Redis DB 15; ручной запуск Gateway в приведённом примере — DB 0.

Каждый скрипт выполняет обычные тесты, go vet, сборку,
проверку интеграционного пакета через go vet и интеграционные тесты.
