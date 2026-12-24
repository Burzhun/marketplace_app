IMAGE ?= efiro-api:local
PLATFORM ?= linux/amd64

.PHONY: run test build image

# The service reads its configuration from the environment and nothing else, so
# a local run exports .env first. Copy .env.example to .env to get started.
run:
	set -a && . ./.env && set +a && go run ./cmd/label-api

test:
	go test -race ./internal/... ./api/...

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o bin/efiro-api ./cmd/label-api

image:
	docker buildx build --platform $(PLATFORM) --tag $(IMAGE) --push .
