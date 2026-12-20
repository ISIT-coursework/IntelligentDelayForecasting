CONTRACTS_DIR := contracts
GO_DIR        := golang
TEL_DIR       := telemetry
GO_MODULES    := $(GO_DIR) $(TEL_DIR)

# Инструменты с закреплёнными версиями (core/tools/*/go.mod) ставятся в core/.bin
# командой `make tools` и имеют приоритет над установленными в системе.
BIN := $(CURDIR)/.bin
export PATH := $(BIN):$(PATH)

BUF              ?= buf
GOLANGCI_LINT    ?= golangci-lint
BREAKING_BRANCH  ?= main

.PHONY: help tools lint go-lint fmt test build vet \
        proto-lint proto-format proto-breaking proto-generate proto-check proto-clean

help: ## Список целей.
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

# --- Инструменты ---------------------------------------------------------------

tools: ## Установить buf, генераторы proto и golangci-lint закреплённых версий в core/.bin.
	cd tools/proto && GOBIN=$(BIN) go install tool
	cd tools/lint && GOBIN=$(BIN) go install tool

# --- Проверки ------------------------------------------------------------------

lint: proto-lint go-lint ## Все линтеры: proto и Go.

go-lint: ## golangci-lint для core/golang и core/telemetry (.golangci.yml).
	@set -e; for m in $(GO_MODULES); do \
		echo "==> golangci-lint $$m"; \
		(cd $$m && $(GOLANGCI_LINT) run --config ../.golangci.yml ./...); \
	done

fmt: proto-format ## Отформатировать Go (gofumpt, goimports) и proto.
	@set -e; for m in $(GO_MODULES); do \
		(cd $$m && $(GOLANGCI_LINT) fmt --config ../.golangci.yml ./...); \
	done

test: ## Юнит-тесты Go: -race, случайный порядок, без кеша. Docker и сеть не нужны.
	@set -e; for m in $(GO_MODULES); do \
		echo "==> go test $$m"; \
		(cd $$m && go test -race -count=1 -shuffle=on ./...); \
	done

build: ## Собрать Go-модули core и telemetry.
	@set -e; for m in $(GO_MODULES); do (cd $$m && go build ./...); done

vet: ## go vet (входит в go-lint; отдельно — для быстрой проверки).
	@set -e; for m in $(GO_MODULES); do (cd $$m && go vet ./...); done

# --- Контракты -----------------------------------------------------------------

proto-lint: ## Линт и формат собственных proto (STANDARD).
	cd $(CONTRACTS_DIR) && $(BUF) lint && $(BUF) format -d --exit-code proto

proto-format: ## Отформатировать собственные proto.
	cd $(CONTRACTS_DIR) && $(BUF) format -w proto

proto-breaking: ## Обратная совместимость контрактов относительно локальной ветки BREAKING_BRANCH (main).
	@if git cat-file -e $(BREAKING_BRANCH):core/contracts/buf.yaml 2>/dev/null; then \
		cd $(CONTRACTS_DIR) && $(BUF) breaking --against '../../.git#branch=$(BREAKING_BRANCH),subdir=core/contracts'; \
	else \
		echo "В $(BREAKING_BRANCH) ещё нет core/contracts — проверка совместимости пропущена."; \
	fi

proto-clean: ## Удалить сгенерированный код (embed.go сохраняются).
	rm -rf $(GO_DIR)/gen/go $(GO_DIR)/gen/openapi/idf.swagger.json
	rm -rf $(TEL_DIR)/gen/go $(TEL_DIR)/gen/openapi/telemetry.swagger.json

proto-generate: proto-lint proto-clean ## Сгенерировать Go, gRPC, gateway, validate и OpenAPI (core и telemetry).
	mkdir -p $(GO_DIR)/gen/go $(GO_DIR)/gen/openapi $(TEL_DIR)/gen/go $(TEL_DIR)/gen/openapi
	cd $(CONTRACTS_DIR) && $(BUF) generate
	cd $(CONTRACTS_DIR) && $(BUF) generate --template buf.gen.telemetry.yaml
	@set -e; for m in $(GO_MODULES); do (cd $$m && go mod tidy && go build ./...); done

proto-check: proto-generate ## Сгенерированный код в git совпадает с proto (для CI).
	@if [ -n "$$(git status --porcelain -- $(GO_DIR)/gen $(TEL_DIR)/gen $(GO_DIR)/go.mod $(GO_DIR)/go.sum $(TEL_DIR)/go.mod $(TEL_DIR)/go.sum)" ]; then \
		git status --porcelain -- $(GO_DIR)/gen $(TEL_DIR)/gen $(GO_DIR)/go.mod $(GO_DIR)/go.sum $(TEL_DIR)/go.mod $(TEL_DIR)/go.sum; \
		echo "Сгенерированный код устарел: выполните 'make -C core proto-generate' и закоммитьте результат."; \
		exit 1; \
	fi

.PHONY: test-e2e-import test-integration
test-e2e-import: ## Импорт 1000 рейсов и повторы на PostgreSQL 17.
	cd $(GO_DIR) && go test -tags=e2e -count=1 -run '^TestImport$$' ./test/integration

test-integration: ## Сервер, доступ, импорт и доставка событий в изолированных контейнерах.
	cd $(GO_DIR) && go test -tags=integration -count=1 ./test/integration

.PHONY: test-e2e-forecast
test-e2e-forecast: ## Прогноз через Kafka и локальную имитацию ML.
	cd $(GO_DIR) && go test -tags=e2e -count=1 -run '^TestForecast$$' ./test/integration

.PHONY: test-e2e-tms
test-e2e-tms: ## Решения диспетчера и сверка неизвестного исхода через имитацию ТМС.
	cd $(GO_DIR) && go test -tags=e2e -count=1 -run '^TestTMS$$' ./test/integration

.PHONY: test-docker test-real-ml
test-docker: ## Запустить Go-тесты в Linux с детектором гонок, без сети на этапе тестов.
	docker build --target builder -t idf-core:test $(GO_DIR)
	docker run --rm --network none -v "$(CURDIR)/$(GO_DIR)/configs/config.example.yaml:/src/configs/config.example.yaml:ro" idf-core:test go test -race -count=1 ./...

test-real-ml: ## Сравнить ответы ML и моста по двум примерам при запущенном prediction.
	cd $(GO_DIR) && go test -tags realml -count=1 -run '^TestRealML$$' ./test/integration
