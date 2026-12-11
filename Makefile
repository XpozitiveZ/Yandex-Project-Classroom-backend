# Classroom

SHELL := /bin/sh
.SHELLFLAGS := -eu -c
MAKEFLAGS += --no-print-directory

.DEFAULT_GOAL := help

.PHONY: help up down stop restart logs ps \
        build run start test-service test-all test test-race \
        fmt vet tidy \
        install \
        proto-gen migrate-create migrate-up migrate-down generate-doc

SERVICES := Auth Courses Lessons Tasks Notifications Gateway

GO    ?= go
BIN   ?= ./bin
DOCKER ?= docker
SWAG  ?= swag

PROTO_DIR      := ./Common/Proto
MIGRATIONS_DIR := ./Common/Migrations
SWAGGER_FILE   := ./Docs/OpenAPI.json
# DEBUG ONLY: хост-подключение к БД.
POSTGRES_PORT  ?= 5432
POSTGRES_URL   ?= postgres://postgres:passwordd@127.0.0.1:$(POSTGRES_PORT)/classroom?sslmode=disable

# --- help ---

help:
	@echo "Запуск:"
	@echo "  make up                      		поднять проект в docker"
	@echo "  make down                    		остановить и удалить контейнеры"
	@echo "  make stop                    		остановить контейнеры"
	@echo "  make start                   		запустить контейнеры"
	@echo "  make restart                 		перезапустить проект"
	@echo "  make logs [SERVICE=auth] [TAIL=n]  логи (SERVICE=auth — один, TAIL=50 — без follow)"
	@echo "  make ps                      		состояние контейнеров"
	@echo ""
	@echo "Разное:"
	@echo "  make install                 		поставить protoc, migrate, mockery, swag"
	@echo "  make proto-gen               		сгенерировать Go-код из .proto"
	@echo "  make migrate-up              		применить миграции с хоста (DEBUG ONLY)"
	@echo "  make psql                     		psql в БД (DEBUG ONLY)"
	@echo "  make generate-doc            		пересобрать Docs/OpenAPI.json"

# --- docker ---

up:
	@$(DOCKER) compose up -d --build
	@curl -fsS -m 2 http://localhost/api/ping

down:
	@$(DOCKER) compose down

stop:
	@$(DOCKER) compose stop

start:
	@$(DOCKER) compose start

restart:
	@$(DOCKER) compose stop
	@$(DOCKER) compose up -d

logs:
	@if [ -n "$(SERVICE)" ]; then \
        $(DOCKER) compose logs \
        	$$(if [ -n "$(TAIL)" ]; then echo "--tail=$(TAIL)"; else echo -f; fi) \
            "$(SERVICE)"; \
    else \
        $(DOCKER) compose logs \
        	$$(if [ -n "$(TAIL)" ]; then echo "--tail=$(TAIL)"; else echo -f; fi); \
    fi

ps:
	@$(DOCKER) compose ps

# --- форматирование и статический анализ ---

fmt:
	@for svc in $(SERVICES); do \
		printf '%-14s' "$$svc"; \
		out=$$( cd $$svc && $(GO) fmt ./... ); \
		if [ -n "$$out" ]; then echo "Изменено:"; echo "$$out"; else echo ok; fi; \
	done

vet:
	@for svc in $(TEST_SERVICES); do \
		printf '%-14s' "$$svc"; \
		( cd $$svc && $(GO) vet ./... ) && echo ok; \
	done

tidy:
	@for svc in $(SERVICES); do \
		printf '%-14s' "$$svc"; \
		( cd $$svc && $(GO) mod tidy ); \
		echo ok; \
	done

# --- установка инструментов ---

install:
	@command -v protoc >/dev/null 2>&1 \
		|| echo "ВНИМАНИЕ: protoc не найден. Windows: winget install protobuf, macOS: brew install protobuf, Debian: apt install protobuf-compiler"
	$(GO) install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	$(GO) install github.com/vektra/mockery/v3@v3.2.3
	$(GO) install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	$(GO) install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	$(GO) install github.com/swaggo/swag/cmd/swag@latest

# --- proto ---

define do-proto
	@command -v protoc >/dev/null 2>&1 || { echo "Не найден protoc: см. make install"; exit 1; }
	@test -f $(PROTO_DIR)/$(2).proto || { echo "Нет $(PROTO_DIR)/$(2).proto"; exit 1; }
	@mkdir -p $(1)/pkg
	@protoc -I $(PROTO_DIR) \
		--go_out=$(1)/pkg --go_opt=paths=import \
		--go-grpc_out=$(1)/pkg --go-grpc_opt=paths=import \
		$(PROTO_DIR)/$(2).proto
	@echo "$(1): ok"
endef

proto-gen: proto-gen-auth proto-gen-courses proto-gen-lessons proto-gen-tasks proto-gen-runner

proto-gen-auth:    ; $(call do-proto,Auth,auth)
proto-gen-courses: ; $(call do-proto,Courses,courses)
proto-gen-lessons: ; $(call do-proto,Lessons,lessons)
proto-gen-tasks:   ; $(call do-proto,Tasks,tasks)
	$(call do-proto,Gateway,tasks)
proto-gen-runner:  ; $(call do-proto,Tasks,runner)
	$(call do-proto,Runner,runner)

# --- миграции (DEBUG ONLY) ---

migrate-create:
	@[ -n "$(name)" ] || { echo "Укажите имя: make migrate-create name=add_users"; exit 1; }
	migrate create -seq -ext sql -dir $(MIGRATIONS_DIR) $(name)

migrate-up:
	@echo "DEBUG ONLY: Применение миграции с хоста на 127.0.0.1:$(POSTGRES_PORT)"
	@$(DOCKER) compose up -d postgres >/dev/null 2>&1 || true
	migrate -path=$(MIGRATIONS_DIR) -database "$(POSTGRES_URL)" up

migrate-down:
	@echo "DEBUG ONLY: Откат миграции с хоста на 127.0.0.1:$(POSTGRES_PORT)"
	@if [ -n "$(name)" ]; then \
		migrate -path=$(MIGRATIONS_DIR) -database "$(POSTGRES_URL)" down $(name); \
	else \
		migrate -path=$(MIGRATIONS_DIR) -database "$(POSTGRES_URL)" down 1; \
	fi

# psql в опубликованную БД с хоста (DEBUG ONLY). Пароль берётся из .env.
.PHONY: psql
psql:
	@$(DOCKER) compose exec -T postgres psql -U postgres -d classroom

# --- OpenAPI ---

generate-doc:
	@command -v "$(SWAG)" >/dev/null 2>&1 || { echo "Не найден swag: make install"; exit 1; }
	@mkdir -p Docs
	@cd Gateway && "$(SWAG)" init -g ./cmd/main.go -o ./docs --parseDependency --parseInternal --outputTypes json
	@cp -f Gateway/docs/swagger.json $(SWAGGER_FILE)
	@cp -f $(SWAGGER_FILE) Gateway/internal/controller/openapi.json
	@echo "готово: $(SWAGGER_FILE)"
