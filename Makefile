# КАДР ВИДЕО — мини-видеоредактор. Управление сборкой и запуском.
# Работает на Linux, macOS и Windows (в WSL или Git Bash; в Windows
# make ставится командой: choco install make  или  winget install GnuWin32.Make).

SHELL := /bin/sh

GO ?= go
BIN_DIR := bin
BIN := $(BIN_DIR)/kadr
# compose-плагин (docker compose) или старый отдельный бинарник (docker-compose)
COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo "docker compose" || echo "docker-compose")

ifeq ($(OS),Windows_NT)
  EXE := .exe
  DOCKER_UID := 1000
  DOCKER_GID := 1000
else
  EXE :=
  DOCKER_UID := $(shell id -u 2>/dev/null || echo 1000)
  DOCKER_GID := $(shell id -g 2>/dev/null || echo 1000)
endif

export DOCKER_UID DOCKER_GID

.DEFAULT_GOAL := help
.PHONY: help build run test test-race vet fmt tidy check \
        docker-build up down logs restart clean clean-media

help: ## Показать список команд
        @grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
         | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

build: ## Собрать бинарник в bin/kadr
        $(GO) build -trimpath -ldflags "-s -w" -o $(BIN)$(EXE) ./cmd/server

run: ## Запустить сервер для разработки (go run)
        $(GO) run ./cmd/server

test: ## Запустить тесты
        $(GO) test ./...

test-race: ## Тесты с детектором гонок (нужен CGO)
        $(GO) test -race ./...

vet: ## Статический анализ go vet
        $(GO) vet ./...

fmt: ## Отформатировать код gofmt
        $(GO) fmt ./...

tidy: ## Проверить зависимости go mod tidy
        $(GO) mod tidy

check: vet test ## vet + тесты (быстрая проверка перед коммитом)

docker-build: ## Собрать Docker-образ
        $(COMPOSE) build

up: ## Собрать и запустить в фоне (http://localhost:8080)
        $(COMPOSE) up -d --build
        @echo "Приложение: http://localhost:$${KADR_PORT:-8080}"

down: ## Остановить и удалить контейнер
        $(COMPOSE) down

logs: ## Смотреть логи контейнера
        $(COMPOSE) logs -f app

restart: ## Перезапустить контейнер с пересборкой
        $(COMPOSE) up -d --build --force-recreate

clean: ## Удалить бинарник и временные файлы Go
        rm -rf $(BIN_DIR)
        $(GO) clean -testcache

clean-media: ## ВНИМАНИЕ: удалить все загруженные и обработанные файлы
        rm -f uploads/* outputs/*
        ls uploads/ outputs/ | grep -v .gitkeep || true
