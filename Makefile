ENV_FILE := .env
DC := docker compose --env-file $(ENV_FILE) -f docker-compose.yml

.PHONY: help env up down rebuild logs build run test test-unit test-integration lint tidy fmt swag

help: ## Показать список команд
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

env: ## Создать .env из примера
	cp .env.example $(ENV_FILE)

up: ## Поднять сервис + mysql + redis
	$(DC) up -d --build

down: ## Остановить и удалить контейнеры (том с данными сохраняется)
	$(DC) down

rebuild: ## Пересобрать и перезапустить
	$(DC) down
	$(DC) up -d --build

logs: ## Логи сервиса
	$(DC) logs -f taskflow

build: ## Собрать бинарник локально
	go build -o bin/taskflow ./cmd/taskflow

run: ## Запустить локально (нужны локальные MySQL/Redis)
	go run ./cmd/taskflow

test: ## Все тесты
	go test ./... -count=1

test-unit: ## Только unit-тесты (без testcontainers)
	go test ./... -short -count=1

test-integration: ## Интеграционные тесты (testcontainers, нужен Docker)
	go test ./internal/store/... -run Integration -count=1

cover: ## Покрытие по критическим пакетам (services/store)
	go test ./internal/services/... ./internal/store/... -covermode=atomic -coverprofile=coverage.out
	go tool cover -func=coverage.out | tail -1

lint: ## go vet
	go vet ./...

fmt: ## gofmt
	gofmt -w -s $(shell find . -name '*.go' -not -path './vendor/*')

tidy: ## go mod tidy
	go mod tidy

swag: ## Перегенерировать Swagger (нужен swag CLI)
	swag init -g cmd/taskflow/main.go -o docs --parseInternal
