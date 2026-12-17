# КАДР ВИДЕО — мини-видеоредактор. Управление сборкой и запуском.
# Работает на Linux, macOS и Windows (в WSL или Git Bash; в Windows
# make ставится командой: choco install make  или  winget install GnuWin32.Make).
#
# ВАЖНО ДЛЯ make: строки рецептов (команды под каждой целью) должны
# начинаться с символа ТАБУЛЯЦИИ, а не с пробелов. Этот файл сохранён
# с табуляцией и Unix-переводами строк (LF). Если редактор при
# редактировании заменит табы на пробелы — make ответит
# «missing separator». Правило то же для перевода строк: CRLF (Windows)
# в Makefile на Linux тоже ломает сборку.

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

# ВАЖНО: здесь НЕТ export KADR_OLLAMA_* — иначе эти дефолты протекали бы
# в docker compose (цели up/restart) и затирали бы его правильный дефолт
# http://host.docker.internal:11434, из-за чего контейнер стучался бы
# на 127.0.0.1 (сам в себя) и ИИ «не подключался».
# Значения пробрасываются в процесс ТОЛЬКО в рецепте run (go run без docker).
# Порядок приоритета для run:
#  1) переменная из окружения (KADR_OLLAMA_MODEL=x make run)
#  2) аргумент make (make run KADR_OLLAMA_MODEL=x)
#  3) дефолт ниже.
# Для docker-запуска (make up) задавайте переменные в .env — см. .env.example.
# Имя модели должно совпадать с выводом `ollama list` на той машине,
# где запущена Ollama (на ноуте своя модель, на ВМ — своя).
KADR_OLLAMA_URL ?= http://127.0.0.1:11434
KADR_OLLAMA_MODEL ?= qwen2.5:1.5b

export DOCKER_UID DOCKER_GID

.DEFAULT_GOAL := help
.PHONY: help build run test test-race vet fmt tidy check \
	docker-build up down logs restart clean clean-media

run: ## Запустить сервер без Docker (go run), напр.: make run KADR_OLLAMA_MODEL=qwen3.5:9b
	KADR_OLLAMA_URL=$(KADR_OLLAMA_URL) KADR_OLLAMA_MODEL=$(KADR_OLLAMA_MODEL) $(GO) run ./cmd/server

help: ## Показать список команд
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
	 | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

build: ## Собрать бинарник в bin/kadr
	$(GO) build -trimpath -ldflags "-s -w" -o $(BIN)$(EXE) ./cmd/server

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
