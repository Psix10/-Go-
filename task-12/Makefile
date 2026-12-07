.DEFAULT_GOAL := help

-include .env
export

GO ?= go
GOOSE ?= goose
PROTOC ?= protoc
COMPOSE ?= docker compose

DATABASE_URL ?= postgres://postgres:postgres@localhost:5444/cashapp?sslmode=disable
REDIS_ADDR ?= localhost:6380
COMPOSE_WAIT_TIMEOUT ?= 180

ifeq ($(OS),Windows_NT)
SHELL := cmd.exe
EXE := .exe
else
SHELL := /bin/sh
EXE :=
endif

.PHONY: help build test bin-dir db-ready
.PHONY: migrate-up migrate-down migrate-status
.PHONY: compose-up compose-down logs proto

help:
	@echo Available targets:
	@echo   make build           Build Gateway and Ledger into bin/
	@echo   make test            Run tests in both Go modules
	@echo   make migrate-up      Start database and apply migrations
	@echo   make migrate-down    Stop apps and roll back one migration
	@echo   make migrate-status  Show migration status
	@echo   make compose-up      Build and start the complete stack
	@echo   make compose-down    Stop stack and keep database volume
	@echo   make logs            Follow application and database logs
	@echo   make proto           Generate protobuf code in both modules

bin-dir:
ifeq ($(OS),Windows_NT)
	if not exist bin mkdir bin
else
	mkdir -p bin
endif

build: bin-dir
	cd ledger && $(GO) build -trimpath -o ../bin/ledger$(EXE) ./cmd/ledger
	cd gateway && $(GO) build -trimpath -o ../bin/gateway$(EXE) .

test:
	cd ledger && $(GO) test ./...
	cd gateway && $(GO) test ./...

db-ready:
	$(COMPOSE) up -d --wait db

migrate-up: db-ready
	$(GOOSE) -dir ./ledger/migrations postgres "$(DATABASE_URL)" up

migrate-status: db-ready
	$(GOOSE) -dir ./ledger/migrations postgres "$(DATABASE_URL)" status

migrate-down: db-ready
	$(COMPOSE) stop gateway ledger
	$(GOOSE) -dir ./ledger/migrations postgres "$(DATABASE_URL)" down

compose-up:
	$(COMPOSE) up -d --build --wait --wait-timeout $(COMPOSE_WAIT_TIMEOUT)

compose-down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f --tail=100 gateway ledger db redis

proto:
	$(PROTOC) -I ./proto --go_out=./ledger --go_opt=paths=source_relative --go-grpc_out=./ledger --go-grpc_opt=paths=source_relative ledger/v1/ledger.proto
	$(PROTOC) -I ./proto --go_out=./gateway --go_opt=paths=source_relative "--go_opt=Mledger/v1/ledger.proto=gateway/ledger/v1;ledgerv1" --go-grpc_out=./gateway --go-grpc_opt=paths=source_relative "--go-grpc_opt=Mledger/v1/ledger.proto=gateway/ledger/v1;ledgerv1" ledger/v1/ledger.proto
