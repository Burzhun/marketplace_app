# Изображения карточек

[Ручки](README.md) · [Обработчик](../../api/http/v1/media.go) · [Сервис](../../internal/media/service.go) · [SQL](../../internal/media/repo.go)

Ключ файла в `media.file`: `(origin_source, origin_id, position)`.
Источник - положительное целое, origin_id - строка, position начинается с 0.
Изображения не разделяются по кабинетам; источник товара не равен маркетплейсу.

## Чтение

GET и HEAD доступны без Bearer-токена и поддерживают три пути:

- `/v1/media/{origin_source}/{origin_id}/{position}`
- тот же путь с `/{filename}`
- тот же путь с `/{checksum}/{filename}`

После чтения БД MIME определяется из байтов. filename должен быть `image.jpg`
для JPEG или `image.png` для PNG. checksum должен совпасть с hex-представлением
хранимой суммы, иначе 404. Сумма вычисляется БД из содержимого.

Успех: `200 image/jpeg` или `image/png`, `Content-Disposition: inline`,
`X-Content-Type-Options: nosniff`, `ETag` с checksum в кавычках,
`Cache-Control: private, no-cache` для URL без checksum (включая filename).
Только URL с проверенным checksum получает
`Cache-Control: private, max-age=31536000, immutable`.
Точное совпадение `If-None-Match` с ETag даёт 304. HEAD не возвращает тело,
но обычная ветвь 200 содержит Content-Type и Content-Length; SQL всё равно читает файл.

```sh
curl --fail-with-body --show-error \
  "${EFIRO_BASE_URL}/v1/media/1/${OFFER_ID}/0" --output image.bin
curl --head "${EFIRO_BASE_URL}/v1/media/1/${OFFER_ID}/0"
```

## Загрузка и удаление

`POST /v1/media/{origin_source}/{origin_id}` принимает ZIP, а DELETE этого же
пути удаляет все позиции. Нужен Bearer-токен входа или токен интеграции из `HTTP_MEDIA_WRITE_TOKENS`.
Допустимы `application/zip` и `application/x-zip-compressed` с параметрами.

```sh
curl --fail-with-body --show-error \
  "${EFIRO_BASE_URL}/v1/media/1/${OFFER_ID}" \
  -H "Authorization: Bearer ${EFIRO_MEDIA_TOKEN}" \
  -H 'Content-Type: application/zip' --data-binary @card.zip
curl --fail-with-body --show-error --request DELETE \
  "${EFIRO_BASE_URL}/v1/media/1/${OFFER_ID}" \
  -H "Authorization: Bearer ${EFIRO_MEDIA_TOKEN}"
```

1. Архив разбирается целиком. Директории, `__MACOSX/`, файлы с точкой в начале
   базового имени и неподдерживаемые расширения пропускаются.
2. PNG/JPG/JPEG сортируются натурально по пути: 2 перед 10. Позиция 0 - главное фото.
3. До записи проверяются заголовки изображений и положительные размеры;
   полного декодирования пикселей и перекодирования нет.
4. SQL вставляет изображения по одному без общей транзакции.
   Занятые позиции остаются прежними (`skipped`), новые имеют `created`.
5. Ответ POST: `201 {"files":[...]}` с position, path, bytes, status, url.
   url - относительный путь без checksum. Сбой БД может оставить часть записей;
   повтор того же архива заполнит отсутствующие позиции.
6. DELETE возвращает 204, в том числе при повторном удалении.

Лимиты: тело HTTP 64 MiB, не больше 30 изображений, каждое до 16 MiB,
суммарно распакованные изображения до 64 MiB. Пустой набор и origin_id
с окончанием `-rich` при загрузке запрещены. Валидация архива завершается до записи.

Замена выполняется через DELETE и новый POST, поэтому не атомарна.
URL без checksum теперь требуют перепроверки перед повторным использованием.
Ответы, закешированные до исправления с годовым immutable, автоматически
не отзываются: таким клиентам нужен новый URL или очистка кеша.
POST не запускает публикацию медиа в маркетплейсы.

| Статус | code | Причина |
|---|---|---|
| 400 / 422 | invalid_request | Параметры пути |
| 400 | broken_archive | ZIP не читается |
| 401 | invalid_media_write_token | Нет подходящего токена |
| 404 | media_file_not_found | Нет файла или не совпали filename/checksum |
| 413 | См. общий HTTP-контракт | Превышен размер HTTP-тела |
| 415 | unsupported_media_type | Неподдерживаемый Content-Type |
| 422 | invalid_media_upload | Лимиты или содержимое архива |
| 500 | internal_error | Ошибка хранения |
