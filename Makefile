.PHONY: build run test clean docker-build docker-up docker-down docker-logs help

BINARY_NAME := bot
MAKEFILE_LIST := help

# По умолчанию показываем справку
.DEFAULT_GOAL := help

MAIN_PATH := ./cmd/bot

# Сборка бинарника
build:
	go build -o $(BINARY_NAME) $(MAIN_PATH)

# Запуск локально (без Docker)
run:
	go run $(MAIN_PATH)

# Тесты
test:
	go test ./...

# Удаление бинарника и кэша
clean:
	rm -f $(BINARY_NAME)
	go clean -cache

# Docker: сборка образа
docker-build:
	docker compose build

# Docker: запуск в фоне
docker-up:
	docker compose up -d

# Docker: остановка
docker-down:
	docker compose down

# Docker: логи
docker-logs:
	docker compose logs -f

# Список целей
help:
	@echo "Доступные цели:"
	@echo "  make build        — собрать бинарник"
	@echo "  make run          — запустить бота локально"
	@echo "  make test         — запустить тесты"
	@echo "  make clean        — удалить бинарник и кэш"
	@echo "  make docker-build — собрать Docker-образ"
	@echo "  make docker-up    — запустить контейнер (фон)"
	@echo "  make docker-down  — остановить контейнер"
	@echo "  make docker-logs  — показать логи контейнера"
