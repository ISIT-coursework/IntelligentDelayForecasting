CONTRACTS_DIR := contracts
GO_DIR        := golang
TEL_DIR       := telemetry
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

proto-clean: ## Удалить сгенерированный код (embed.go сохраняются).
	rm -rf $(GO_DIR)/gen/go $(GO_DIR)/gen/openapi/idf.swagger.json
	rm -rf $(TEL_DIR)/gen/go $(TEL_DIR)/gen/openapi/telemetry.swagger.json

proto-generate: proto-lint proto-clean ## Сгенерировать Go, gRPC, gateway, validate и OpenAPI (core и telemetry).
	mkdir -p $(GO_DIR)/gen/go $(GO_DIR)/gen/openapi $(TEL_DIR)/gen/go $(TEL_DIR)/gen/openapi
	cd $(CONTRACTS_DIR) && $(BUF) generate
	cd $(CONTRACTS_DIR) && $(BUF) generate --template buf.gen.telemetry.yaml
	cd $(GO_DIR) && go mod tidy && go build ./...
	cd $(TEL_DIR) && go mod tidy && go build ./...

build: ## Собрать Go-модули core и telemetry.
	cd $(GO_DIR) && go build ./...
	cd $(TEL_DIR) && go build ./...

vet: ## go vet.
	cd $(GO_DIR) && go vet ./...
	cd $(TEL_DIR) && go vet ./...

test: ## Тесты Go-модулей.
	cd $(GO_DIR) && go test ./...
	cd $(TEL_DIR) && go test ./...
