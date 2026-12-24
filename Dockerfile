FROM golang:1.27-alpine3.24 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/efiro-api \
    ./cmd/label-api

FROM alpine:3.24

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app

COPY --from=builder --chown=app:app /out/efiro-api /app/efiro-api

USER 10001:10001

EXPOSE 8080

ENTRYPOINT ["/app/efiro-api"]
