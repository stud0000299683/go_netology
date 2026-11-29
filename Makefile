ifneq (,$(wildcard .env))
include .env
export
endif

POSTGRES_USER ?= postgres
POSTGRES_PASSWORD ?= postgres
POSTGRES_DB ?= cashapp
POSTGRES_PORT ?= 5432
GATEWAY_PORT ?= 8080
LEDGER_PORT ?= 50051
LEDGER_ADDR ?= ledger:50051
REQUEST_TIMEOUT ?= 2s

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto db-up

GO ?= go
PROTOC ?= protoc
BIN_DIR := $(CURDIR)/bin

build:
	cd homework12/gateway && $(GO) build -o $(BIN_DIR)/gateway .
	cd homework12/ledger && $(GO) build -o $(BIN_DIR)/ledger ./cmd/ledger

test:
	cd homework12/gateway && $(GO) test ./...
	cd homework12/ledger && $(GO) test ./...

db-up:
	docker compose up -d db

migrate-up: db-up
	$(if $(DATABASE_URL),,$(error DATABASE_URL is empty. Copy .env.example to .env))
	docker compose exec -T db sh -c "until pg_isready -U $(POSTGRES_USER) -d $(POSTGRES_DB); do sleep 1; done"
	$(GO) run github.com/pressly/goose/v3/cmd/goose@v3.24.3 -dir ./homework12/ledger/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	$(if $(DATABASE_URL),,$(error DATABASE_URL is empty. Copy .env.example to .env))
	$(GO) run github.com/pressly/goose/v3/cmd/goose@v3.24.3 -dir ./homework12/ledger/migrations postgres "$(DATABASE_URL)" down

compose-up:
	docker compose up -d --build

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway db

proto:
	$(PROTOC) -I ./proto \
		--go_out=./homework12/ledger --go_opt=paths=source_relative \
		--go-grpc_out=./homework12/ledger --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	$(PROTOC) -I ./proto \
		--go_out=./homework12/gateway --go_opt=paths=source_relative \
		--go-grpc_out=./homework12/gateway --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
