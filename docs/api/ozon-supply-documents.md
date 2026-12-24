# Документы грузомест Ozon

[Ручки](README.md) · [Обработчик](../../api/http/v1/label.go) · [SQL](../../internal/label/repo.go)

Оба GET-маршрута требуют Bearer-токен входа из `POST /v1/login`.

- `/v1/ozon/supply/erp/{erp_supply_id}/document/status?client_id=...`
- `/v1/ozon/supply/erp/{erp_supply_id}/document?client_id=...`

Обязательны внешний ID поставки ERP и `client_id` кабинета Ozon.
Это выдача общего PDF перевозки, не отдельной этикетки заказа.

1. SQL ищет `ozon_order.supply_posting` в выбранном кабинете и связанный `posting`.
2. Через `carriage_posting` находит `carriage` и `carriage_document`.
3. Если поставки нет - 404. Пока перевозка не связана, состояние по умолчанию
   `waiting_allocation`. Готовность определяется наличием строки документа.
4. `/status` возвращает 200 JSON без загрузки PDF из БД.
5. `/document` возвращает 202 JSON с `Retry-After: 60`, пока файла нет;
   после сохранения возвращает 200 PDF. Ответы этих успешных ветвей имеют `Cache-Control: no-store`.

JSON: `carriageId` (опускается при нуле), `state`, `ready`, `containersCount`,
`postingNumbers`, `scope: "carriage"`. Список номеров относится ко всей перевозке.
PDF имеет `X-Ozon-Carriage-Id`, `X-Document-Scope: carriage` и имя
`ozon-carriage-<id>.pdf`. Несколько поставок ERP могут получить один PDF;
печатайте с учётом carriage ID. Порядок страниц не задаёт соответствие заказам.

```sh
curl --fail-with-body --show-error --get \
  "${EFIRO_BASE_URL}/v1/ozon/supply/erp/${ERP_SUPPLY_ID}/document/status" \
  -H "Authorization: Bearer ${EFIRO_LOGIN_TOKEN}" \
  --data-urlencode "client_id=${OZON_CLIENT_ID}"
```

Для скачивания используйте тот же запрос без `/status`; сначала проверяйте
HTTP-статус и Content-Type. `curl --fail-with-body` не считает 202 ошибкой.

| Статус | code | Причина |
|---|---|---|
| 400 | invalid_ozon_supply_document | Отсутствует client_id |
| 404 | supply_document_not_found | Нет поставки в выбранном кабинете |
| 500 | internal_error | Ошибка БД или несколько различных результатов перевозок |

API не обращается к Ozon и не создаёт документ. Его сохраняет
[daemon-ozon-supply-document-load](../../../daemon-efiro/docs/ozon/daemon-ozon-supply-document-load.md)
после работы [pickup-воркера](../../../daemon-efiro/docs/ozon/daemon-ozon-supply-publish.md).
