# Карточки 1688

[Ручки](README.md) · [Обработчик](../../api/http/v1/card1688.go) · [SQL](../../internal/card1688/repo.go)

GET-запросы требуют Bearer-токен входа из `POST /v1/login`. Маршруты выборки сохранённых вариантов из `"1688".card`:

- `/v1/1688/card/{offer_id}` - все SKU товара.
- Тот же путь с `?sku_id=...` - один конкретный вариант.
- `/v1/1688/card?offer_ids=10&offer_ids=20` - пакет товаров.

Без `id` и `offer_ids` запрос `/v1/1688/card?page=1` возвращает страницу из
`"1688".card`: название `title`, цену `price`, картинку `image` и
остальные сохранённые поля. Эту выдачу используют страницы «Каталог товаров»
и «Выбор КТ». Размер страницы — 50 записей; страницы нумеруются с 1.
Пустой массив означает, что следующей страницы нет.

Для прямой ссылки на детали `/catalog/<id>` клиент вызывает
`GET /v1/1688/card?id=<id>`. Запрос выбирает карточку из `"1688".card`
по полю `id`, независимо от страницы каталога. Каждый клик «Детали» загружает
актуальный объект, даже если товар уже есть в списке или открывался ранее.
Параметр `id` — одна непустая строка, включая UUID; его нельзя совмещать
с `offer_ids`. Ответ — один объект товара `200 {"id":"...","offer_id":10,...}`
без обёртки `data` и массива. При отсутствии карточки — `404 card_not_found`.

Offer ID и SKU ID — положительные int64. Пакет принимает от 1 до 100 значений, включая
повторяющиеся; SQL с ANY не размножает строки при повторении ID.
В одиночной ручке `/v1/1688/card/{offer_id}` фильтр `sku_id` принимает
ровно одно непустое положительное целое значение.

SQL выборки списков сортирует по offer_id и sku_id, NULL SKU первым. Для списков возвращается
`200 {"data":[...]}`, включая пустой массив при отсутствии товара или варианта.
SKU отсутствует у товара без вариантов (`sku_id: null`). API не загружает
недостающие данные и не ставит товары в очередь.

Карточка содержит `id`, `offer_id`, `sku_id`, `title`, `category_id`, `price`,
`category`, `image`, `description_images`, размеры, вес и `attributes`,
а также цены `ozon_price` / `wb_price`, маржу `ozon_markup` / `wb_markup`,
`orders_count`, `orders_sum`, `sellers_count` и `stores`.
Поля маркетплейсов заполняются при постраничной выборке и получении по `id`;
исходная выборка по `offer_id` / `offer_ids` их не загружает.
`image` - одна строка или null; прежнего массива `images` нет.
`dimension_unit: "mm"`, `weight_unit: "g"` добавляются сервисом без пересчёта,
даже если значения отсутствуют. `created_at` и `updated_at` не выдаются.
Полные типы и nullable-поля описаны в [OpenAPI](../v1/openapi.yaml).

`sellers_count` — число совпавших записей `wb_card.nomenclature` по `vendor_code`
до ограничения `LIMIT 1`; если совпадений нет, значение равно null. Это не число
уникальных магазинов. Старого поля `seller_name` на уровне карточки больше нет;
название каждого магазина находится в `stores[].seller_name`.

## Размещение в магазинах

При получении карточки по `id` поле `stores` содержит массив записей WB.
В остальных выборках поле равно null. Если запрос деталей выполнен успешно,
но размещений нет, возвращается `stores: []`. Ошибка выборки размещений
возвращается как `500 internal_error`, а не как успешный пустой результат.

| Поле | Тип JSON | Источник |
| --- | --- | --- |
| `seller_name` | string или null | `wb_common.seller.trade_mark` |
| `platform` | string | Сейчас всегда `"wb"`; данные Ozon в эту выборку не входят |
| `price` | number или null | `wb_card.price.price`, рубли |
| `amount` | integer (int32) или null | `wb_card.stock.amount` |

Для поиска используется `vendor_code = "<offer_id>-<sku_id>"`; если SKU отсутствует,
используется только `offer_id`. Идентификаторы преобразуются из int64 без потери
точности. Результат сортируется по `nm_id` по убыванию и ограничен 100 строками.
Остатки не суммируются: записи по разным складам или вариантам могут создавать
несколько строк для одного магазина. Поэтому длина `stores` может отличаться
от `sellers_count`.

В efiro-admin таблица «Размещение в магазинах» использует эти четыре поля.
Статус вычисляется на клиенте: «Продаётся», если цена указана и `amount > 0`,
иначе «Не продаётся». Нулевая цена считается указанной; null и пустая цена — нет.
Отдельного поля статуса в ответе API нет.

Пример основных полей ответа на `GET /v1/1688/card?id=8000000001`:

```json
{
  "id": "8000000001",
  "offer_id": 1001,
  "sku_id": 1,
  "title": "Товар",
  "price": 12.5,
  "sellers_count": 1,
  "stores": [
    {
      "seller_name": "Магазин WB",
      "platform": "wb",
      "price": 3592,
      "amount": 70
    }
  ]
}
```

## Примеры запросов

```sh
curl --fail-with-body --show-error --get -H "Authorization: Bearer ${EFIRO_LOGIN_TOKEN}" \
  "${EFIRO_BASE_URL}/v1/1688/card/${OFFER_ID}" --data-urlencode "sku_id=${SKU_ID}"
curl --fail-with-body --show-error --get -H "Authorization: Bearer ${EFIRO_LOGIN_TOKEN}" "${EFIRO_BASE_URL}/v1/1688/card" \
  --data-urlencode "offer_ids=${OFFER_ID}" --data-urlencode "offer_ids=${SECOND_OFFER_ID}"
curl --fail-with-body --show-error --get -H "Authorization: Bearer ${EFIRO_LOGIN_TOKEN}" "${EFIRO_BASE_URL}/v1/1688/card" \
  --data-urlencode "id=${CARD_ID}"
```

Невалидный id карточки: `400 invalid_card_id`;
карточка по id не найдена: `404 card_not_found`;
невалидные ID/пакет: `400 invalid_offer_ids`; ошибочный sku_id:
`400 invalid_sku_id`; ошибка БД: `500 internal_error`.
Данные готовит [загрузчик 1688](../../../daemon-efiro/docs/1688/daemon-1688-card-load.md).
