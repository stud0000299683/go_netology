ifneq (,$(wildcard .env))
include .env
export
endif

GO ?= go
PROTOC ?= protoc

.PHONY: proto test build compose-up compose-public compose-down logs

proto:
	$(PROTOC) -I ./proto \
		--go_out=./auth --go_opt=paths=source_relative \
		--go-grpc_out=./auth --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto
	$(PROTOC) -I ./proto \
		--go_out=./ledger --go_opt=paths=source_relative \
		--go-grpc_out=./ledger --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	$(PROTOC) -I ./proto \
		--go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto proto/ledger/v1/ledger.proto

test:
	cd auth && $(GO) test ./...
	cd ledger && $(GO) test ./...
	cd gateway && $(GO) test ./...

build:
	cd auth && $(GO) build -o ../bin/auth ./cmd/auth
	cd ledger && $(GO) build -o ../bin/ledger ./cmd/ledger
	cd gateway && $(GO) build -o ../bin/gateway .

compose-up:
	docker compose up -d --build

compose-public:
	docker compose --profile public up -d --build

compose-down:
	docker compose --profile public down

logs:
	docker compose logs -f gateway auth ledger
