CONTRACTS_DIR := contracts
GO_DIR        := golang
BUF           ?= buf

.PHONY: help proto-lint proto-format proto-breaking proto-generate proto-clean build test vet

help: ## Список целей.
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

proto-lint: ## Линт собственных proto (STANDARD).
	cd $(CONTRACTS_DIR) && $(BUF) lint && $(BUF) format -d --exit-code proto

proto-format: ## Отформатировать собственные proto.
	cd $(CONTRACTS_DIR) && $(BUF) format -w proto

proto-breaking: ## Проверка обратной совместимости относительно main.
	cd $(CONTRACTS_DIR) && $(BUF) breaking --against '../../.git#branch=main,subdir=core/contracts'

proto-clean: ## Удалить сгенерированный код.
	rm -rf $(GO_DIR)/gen/go $(GO_DIR)/gen/openapi/idf.swagger.json

proto-generate: proto-lint proto-clean ## Сгенерировать Go, gRPC, gateway, validate и OpenAPI.
	mkdir -p $(GO_DIR)/gen/go $(GO_DIR)/gen/openapi
	cd $(CONTRACTS_DIR) && $(BUF) generate
	cd $(GO_DIR) && go mod tidy && go build ./...

build: ## Собрать Go-модуль.
	cd $(GO_DIR) && go build ./...

vet: ## go vet.
	cd $(GO_DIR) && go vet ./...

test: ## Тесты Go-модуля.
	cd $(GO_DIR) && go test ./...
