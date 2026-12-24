# Этикетки заказов

[Ручки](README.md) · [Обработчик](../../api/http/v1/label.go) · [SQL](../../internal/label/repo.go)

`GET /v1/label/{source}/{posting_number}` выдаёт уже сохранённый файл без Bearer-токена.
При `source=1` нужен posting_number Ozon, при `source=2` - ID сборочного задания WB.
Транспортный track_number не используется; кабинет в запрос не добавляется.

1. Обработчик проверяет платформу и номер.
2. Для Ozon SQL ищет владельца в `ozon_order.posting`, затем файл в
   `ozon_order.label` по кабинету и номеру. Приоритет у `big_label`.
3. Если номер есть у двух кабинетов, API возвращает 409, даже когда PDF
   сохранён только у одного. Если владельца или PDF нет - 404.
4. Для WB SQL связывает `wb_order.order` и `wb_order.label` по внутреннему UUID,
   а ищет по внешнему `order_id`.
5. Возвращается `200`, `Content-Disposition: inline` и имя файла из номера.
   Ozon отдаётся как PDF; для WB MIME определяется по содержимому (обычно PNG).

Этикетки заранее сохраняют [воркеры Ozon](../../../daemon-efiro/docs/ozon/daemon-ozon-label-load.md)
и [WB](../../../daemon-efiro/docs/wb/daemon-wb-label-load.md).
Запрос не создаёт задания загрузки и не удаляет файл.

```sh
curl --fail-with-body --show-error \
  "${EFIRO_BASE_URL}/v1/label/1/${OZON_POSTING_NUMBER}" --output label.pdf
curl --fail-with-body --show-error \
  "${EFIRO_BASE_URL}/v1/label/2/${WB_ORDER_ID}" --output label.png
```

| Статус | code | Причина |
|---|---|---|
| 400 / 422 | invalid_request | Некорректный source или параметры пути |
| 404 | label_not_found | Нет сохранённой этикетки |
| 409 | label_ambiguous | Номер Ozon принадлежит нескольким кабинетам |
| 500 | internal_error | Ошибка хранения |

Этикетка заказа и общий документ грузомест Ozon - разные ресурсы.
Поиск WB опирается на глобальную уникальность `order_id` в текущей схеме.
Переход на уникальность внутри кабинета потребует согласованного изменения
схемы, поиска и HTTP-контракта.
