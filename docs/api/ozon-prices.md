# Обновление цены Ozon

[Ручки](README.md) · [Обработчик](../../api/http/v1/ozoncard.go) · [SQL](../../internal/ozoncard/repo.go)

`POST /v1/ozon/card/price?offer_id=…` принимает себестоимость в CNY.
Нужен Bearer-токен входа из `POST /v1/login` либо отдельный токен интеграции из
`HTTP_PRICE_WRITE_TOKENS`. Токен медиа не даёт доступ, если его отдельно не
включили в этот список.

```sh
curl --fail-with-body --show-error \
  "${EFIRO_BASE_URL}/v1/ozon/card/price" \
  --url-query "offer_id=${OZON_OFFER_ID}" \
  -H "Authorization: Bearer ${EFIRO_PRICE_TOKEN}" \
  -H 'Content-Type: application/json' --data '{"cost":"105.00"}'
```

1. Middleware проверяет токен до обработчика.
2. Обработчик декодирует один JSON-объект; неизвестные поля и лишний JSON отклоняются.
3. Сервис требует cost > 0, не больше `9999999999999999.99`, без дробной
   части меньше копейки. Пример использует строку; текущий декодер принимает и JSON-число.
4. SQL ищет `ozon_card.card` по offer_id и создаёт `ozon_card.price_queue`.
   Существующее доступное задание обновляет cost, created_at, locked_at и сбрасывает attempt.
5. Пока locked_at существующей задачи в будущем, возвращается 409 без перезаписи.
   Успех: `202` без тела. Это подтверждение сохранения задания, не публикации цены.

[daemon-ozon-price-publish](../../../daemon-efiro/docs/ozon/daemon-ozon-price-publish.md)
рассчитывает и публикует цену отдельно. API сам Ozon не вызывает и исходную
карточку 1688 не изменяет. Повторный POST может обновить доступное задание;
при занятой очереди нужен повтор позднее.

| Статус | code |
|---|---|
| 400 | invalid_cost |
| 401 | invalid_price_write_token |
| 404 | ozon_card_not_found |
| 409 | ozon_price_busy |
| 500 | internal_error |

Пустой список серверных токенов полностью запрещает запись цен.
