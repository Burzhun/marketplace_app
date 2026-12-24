# Документы поставок WB

[Ручки](README.md) · [Обработчик](../../api/http/v1/label.go) · [SQL](../../internal/label/repo.go)

Оба маршрута требуют Bearer-токен входа из `POST /v1/login` и возвращают один и тот же сохранённый PNG со штрихкодом.

- `GET /v1/wb/supply/erp/{erp_supply_id}/document` - внешний ID ERP.
- `GET /v1/wb/supply/wb/{wb_supply_id}/document` - внешний ID WB вида `WB-GI-...`.

SQL связывает `wb_order.supply_document` с `wb_order.supply` по внутреннему UUID,
затем выбирает по указанному внешнему ID. Это не накладная и не комплект документов.
Результат: `200 image/png`, `Content-Disposition: inline`, имя `<id>.png`.

```sh
curl --fail-with-body --show-error \
  -H "Authorization: Bearer ${EFIRO_LOGIN_TOKEN}" \
  "${EFIRO_BASE_URL}/v1/wb/supply/erp/${ERP_SUPPLY_ID}/document" --output supply.png
curl --fail-with-body --show-error \
  -H "Authorization: Bearer ${EFIRO_LOGIN_TOKEN}" \
  "${EFIRO_BASE_URL}/v1/wb/supply/wb/${WB_SUPPLY_ID}/document" --output supply.png
```

Если поставка или файл отсутствуют: `404 supply_document_not_found`.
Ошибка БД: `500 internal_error`. Отдельного состояния ожидания и 202 здесь нет.
Документ заранее сохраняет
[daemon-wb-supply-document-load](../../../daemon-efiro/docs/wb/daemon-wb-supply-document-load.md).
API не обращается к WB, не ставит задачи и не удаляет скачанный файл.
