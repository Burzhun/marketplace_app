# Выполнение, диагностика и тесты

[Эксплуатация](README.md) · [Правила HTTP](../api/README.md)

Fx запускает основной listener и при настройке отдельный redirect listener.
Ошибка открытия порта прерывает старт; неожиданная ошибка Serve вызывает
остановку приложения. При завершении вызывается Shutdown HTTP-сервера.
ReadHeaderTimeout - 10 секунд, лимит тела - 64 MiB.

`GET /api/ping` возвращает 204 без PostgreSQL. Поэтому при работающем ping
прикладные запросы могут возвращать 500 или 404. Ошибки 5xx логируются;
внешний ответ не содержит внутреннюю причину.

| Симптом                | Что проверить                                                            |
| ---------------------- | ------------------------------------------------------------------------ |
| 404 этикетки/документа | Правильность ID, наличие связей и файла, работу соответствующего воркера |
| 202 документа Ozon     | Поля state/ready и работу pickup/document воркеров; Retry-After 60       |
| 409 этикетки Ozon      | Один posting_number в нескольких кабинетах                               |
| 409 цены               | Аренду строки price_queue и работу price-publish                         |
| 401 записи             | Нужный набор токенов, отсутствие пробелов, обновление процесса           |
| Старое изображение     | Клиентский кеш, URL и checksum после замены                              |

## Проверки разработки

Из корня efiro-api:

```sh
GOWORK=off go test ./... -count=1
```

Интеграционные тесты требуют отдельного тестового PostgreSQL с правом создания
БД. Тесты создают и удаляют свои временные базы. Пример для локального сервера:

```sh
GOWORK=off \
LABEL_TEST_DATABASE_URL='postgres://sai@localhost:5432/postgres?sslmode=disable' \
CARD1688_TEST_DATABASE_URL='postgres://sai@localhost:5432/postgres?sslmode=disable' \
OZON_PRICE_TEST_DATABASE_URL='postgres://sai@localhost:5432/postgres?sslmode=disable' \
ORDER_TEST_DATABASE_URL='postgres://sai@localhost:5432/postgres?sslmode=disable' \
STORE_TEST_DATABASE_URL='postgres://sai@localhost:5432/postgres?sslmode=disable' \
go test -race ./... -count=1
```

Для PowerShell те же переменные задаются в окружении процесса, затем запускается
обычный набор тестов:

```powershell
$testDsn = 'postgresql://postgres@127.0.0.1:5432/postgres?sslmode=disable'
foreach ($testKey in @(
    'LABEL_TEST_DATABASE_URL',
    'CARD1688_TEST_DATABASE_URL',
    'OZON_PRICE_TEST_DATABASE_URL',
    'ORDER_TEST_DATABASE_URL',
    'STORE_TEST_DATABASE_URL'
)) {
    [Environment]::SetEnvironmentVariable($testKey, $testDsn, 'Process')
}
go test -count=1 ./...
```

Порт и пользователь в примере должны указывать на отдельный тестовый сервер.
Проверки заказов включают комбинации ID, площадки, статуса и дат, включение
нижней и исключение верхней границы периода, 30-дневную статистику и счётчик уникальных SKU.
HTTP-тесты проверяют в том числе `400` для нечислового ID и переполнения int64.
Для `go test -race` нужны `CGO_ENABLED=1` и доступный C-компилятор.

Без этих переменных соответствующие тесты пропускаются. DSN production
для тестов не используйте. Наличие команды в инструкции не означает,
что полный набор интеграционных тестов запускался при редактировании документации.
