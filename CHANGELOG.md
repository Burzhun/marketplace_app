# Changelog

## Unreleased

- `GET /v1/orders` accepts an optional numeric `id` filter alongside marketplace,
  status and creation dates. Invalid characters and values outside the signed
  int64 range return `400 text/plain`; an empty ID leaves the filter disabled.
  The creation-date range includes `date_from` and excludes `date_to`.
- Order statistics include `data[].count`, the number of distinct Ozon posting
  numbers per status, and `products_count`, the count of distinct SKU identifiers
  across raw/translated 1688 cards and JD cards, using offer IDs for 1688 cards
  without a SKU. Daily statistics still combine Ozon and WB by creation date.
- `GET /v1/1688/card?id=...` returns a single card object and responds with
  `404 card_not_found` when it does not exist. List queries retain the `data` array.
- Card details include WB placements in `stores`: `seller_name`, `platform`,
  `price` and `amount`. The card-level `seller_name` has been replaced by
  `sellers_count`, which counts matching WB nomenclature records.
- `POST /v1/media/{origin_source}/{origin_id}` uploads a card's images as a ZIP
  archive over the existing HTTPS listener. The archive's PNG and JPEG files are
  sorted naturally by path and become positions from `0`, the main image.
- The upload only creates: a taken position keeps its image and is reported as
  `skipped`, so the method is `POST` rather than `PUT` and a stored URL keeps
  its image. Images are written one by one, without a transaction.
- Uploaded images are stored as they arrive, JPEG or PNG, and `Content-Type`
  follows the stored bytes. Ozon accepts both formats, while re-encoding photos
  to PNG made them eight times larger and was the slowest part of an upload;
  only the image header is read now, to check the 1200x1600 size.
- `DELETE /v1/media/{origin_source}/{origin_id}` removes every image of a card,
  which is how a gallery is replaced.
- Both write endpoints need a Bearer token from `HTTP_MEDIA_WRITE_TOKENS`, a
  comma-separated list that keeps rotation free of downtime. An empty variable
  leaves the service read-only. The tokens never reach logs or the config dump.
- `media-upload` is gone: card images are uploaded through the API, and
  rich-content images are not uploaded by this service at all.

## 0.2.0

- The HTTP layer is built on [echox](https://github.com/uchaloop/echox) and
  [httpx](https://github.com/uchaloop/httpx): errors are RFC 9457 Problem
  Details (`application/problem+json`) with the codes `label_not_found`,
  `media_file_not_found`, `invalid_request` and `internal_error` instead of
  `{"message": ...}`; panics are recovered and 5xx responses are logged.
- A path value that is not a number is `400`; a number out of range (`source`
  other than `1`, `origin_source` below `1`, a negative `position`) is `422`.
- `GET /api/ping` answers `204 No Content`.
- The whole route table lives in `api/http/routes.go`; handler tests run through
  it with `httpx/apitest`.
- Repositories use typed fetches and transactions of `pgfx` 0.8.0.
- The label's `Content-Disposition` quotes the file name only when the posting
  number needs it.
- `standalone local uploader` accepts only 1200x1600 PNG and JPEG images. A card with any
  other image is not uploaded at all; the error lists every failed file, so a
  card is fixed in one pass.
- `standalone local uploader --rich` uploads rich-content images instead: 708x708 or
  1416x708, into an origin id ending with `-rich`, so they stay out of the card
  gallery.
- Every uploaded image is decoded and re-encoded as PNG at the best compression
  level: lossless and usually 10-20% smaller than PNGs exported by editors.
  `GET /v1/media/...` serves the stored PNG as is.
- Removed the `--url` and `--position` flags of `standalone local uploader` together with
  the HTTPS download: images are prepared locally at 1200x1600, and supplier
  URLs almost never have that size. Local files keep taking their position from
  the numeric file name.
- Removed `docs/media_file_position.sql`, an outdated copy of a migration that
  contradicted the current schema; migrations live in `../sql`.
- README, CHANGELOG, and the OpenAPI descriptions are in English.

## 0.1.1

- The label is read directly from `ozon_order.label` by
  `(source, posting_number)`, without a JOIN on the internal `posting_id`.
- Kubernetes readiness and liveness probes moved to the public `/ping` on the
  main HTTP port; the separate health port and the PostgreSQL check are gone.
- Images of a source card got an explicit `position`: for local files it equals
  the numeric name (`0.png` -> `0`), for URLs it is set with `--position`.
- A file in `media.file` is addressed by the composite key
  `(origin_source, origin_id, position)`: the surrogate `uuid` is gone from the
  schema and the code. Migration: `../sql/038_media_file_composite_key.sql`.
- `checksum` is back in the schema as a generated column
  `GENERATED ALWAYS AS (sha256(content)) STORED`: `ETag` is read from the
  database instead of being computed on every request.
- Media endpoints moved to `GET` and
  `HEAD /v1/media/{origin_source}/{origin_id}/{position}`.
- The label moved to `GET /v1/label/{source}/{posting_number}`: both endpoints
  live under a common version prefix. The old paths are not supported.
- `standalone local uploader` does not overwrite an occupied position: the insert uses
  `ON CONFLICT (origin_source, origin_id, position) DO NOTHING`, a rerun prints
  `skipped` and succeeds.
- The service can terminate TLS itself: `HTTP_TLS_CERT_FILE`,
  `HTTP_TLS_KEY_FILE` and the optional `HTTP_REDIRECT_ADDRESS`, which answers
  `308` to `https://`. The pair is read at startup; a broken or missing file
  fails the start.

## 0.1.0

Read-only HTTP API that serves stored Ozon Crossborder realFBS shipping labels
and prepared PNG images for marketplaces.

- Added a public `GET /media/{id}` returning a PNG file from `media.file` by
  UUID.
- Added `HEAD /media/{id}` returning the file headers without the content.
- Media responses carry `ETag` and an immutable cache policy; the conditional
  `If-None-Match` request is answered with `304 Not Modified`.
- Added the non-deployed `standalone local uploader` CLI that atomically uploads the PNG/JPEG
  images of one source card into `media.file`; JPEG is converted to PNG.
  Uploading from a public HTTPS URL is supported.
- Upload lives in the `internal/media` domain next to reading: one
  `media.Service` with `Get` for the HTTP API and `Upload` for the CLI, one
  `media.Repository` with `FetchFile` and the transactional `SaveCard`. There is
  no separate `internal/mediaupload` domain anymore; the applications differ
  only in their `fx` wiring.
- `standalone local uploader` checks the arguments before connecting to PostgreSQL and
  answers a wrong invocation with a hint and exit code `2`; code `1` is left for
  a failed upload. A startup error is printed once, without the `fx` dependency
  graph dump.
- `GET /{source}/{posting_number}` - the stored PDF label by posting number;
  only source `1` (Ozon) is supported for now.
- The label lookup takes `source` into account in the `ozon_logistic.label` and
  `ozon_logistic.posting` tables.
- `GET /ping` - health check.
- `GET /docs/v1/openapi.yaml` - static embedded OpenAPI 3.0 specification.
- Layered structure (`api/http` + `api/http/v1` + the `internal/label` domain)
  on echo, `pgfx` and `zslogfx`, wired with `fx`.
- Reads the shared `ozon_logistic.label` table; labels are downloaded and stored
  by the `daemon-efiro` worker.
- Added an Alpine Docker image and a test Kubernetes configuration for running
  through `ClusterIP` and `kubectl port-forward`.
- Added a PostgreSQL readiness check, a fixed unprivileged UID/GID,
  `RuntimeDefault` seccomp, a disabled service account token,
  `imagePullSecret`, Kustomization, and update and removal instructions.

- Добавлена защищённая ручка POST /v1/ozon/card/{offer_id}/price с себестоимостью CNY и очередью Ozon; активное задание возвращает 409.
