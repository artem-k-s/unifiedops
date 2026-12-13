.PHONY: help check vet build proto proto-check test test-short test-unit test-integration test-tls test-smoke test-all test-coverage test-db-up test-db-down test-db-status gen-test-certs require-test-db docker-up docker-down docker-logs docker-rebuild clean clean-certs

GO ?= go
VERSION := $(strip $(file <VERSION))
REVISION ?= $(shell git rev-parse HEAD)
BIN_DIR ?= bin
EXE := $(if $(filter windows,$(GOOS)),.exe)
BUILD_FLAGS = -mod=readonly -trimpath -buildvcs=false -ldflags "-X main.version=$(VERSION) -X main.revision=$(REVISION)"
COMPOSE = docker compose -f go-deployment/docker-compose.yml
TEST_COMPOSE = $(COMPOSE) --profile test
RUN_DB_TEST = if [ -z "$$TEST_DATABASE_URL" ]; then \
  PGPASSWORD=$$($(TEST_COMPOSE) exec -T postgres-test printenv POSTGRES_PASSWORD) || exit 1; \
  address=$$($(TEST_COMPOSE) port postgres-test 5432) || exit 1; \
  export PGPASSWORD TEST_DATABASE_URL="postgresql://aidevops@$$address/aidevops_test?sslmode=disable"; \
fi; $(GO) -C control-plane-go test -count=1 -p 1

help: ## Show this help message
	@echo "UnifiedOps - Makefile Commands"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# Test Database Management
test-db-up: ## Start the isolated Compose test database
	$(TEST_COMPOSE) up -d --build --wait postgres-test
	$(TEST_COMPOSE) port postgres-test 5432

test-db-down: ## Stop test database
	$(TEST_COMPOSE) stop postgres-test
	@echo "✅ Test database stopped"

test-db-status: ## Check test database status
	$(TEST_COMPOSE) ps postgres-test

require-test-db:
	@if [ -z "$$TEST_DATABASE_URL" ]; then $(MAKE) test-db-up; fi

# Certificate Generation
gen-test-certs: ## Generate test certificates for TLS/mTLS tests
	@echo "🔐 Generating test certificates..."
	cd control-plane-go/testdata && bash generate-test-certs.sh
	@echo "✅ Test certificates generated"

# Testing
check: vet test-short ## Vet and run fast tests for both Go modules

vet: ## Run go vet for both Go modules
	$(GO) -C control-plane-go vet ./...
	$(GO) -C infra-agent-go vet ./...

test: test-all ## Run all tests

test-short: gen-test-certs ## Run fast tests (no database)
	@echo "🧪 Running short tests..."
	$(GO) -C control-plane-go test -count=1 -short -v ./...
	$(GO) -C infra-agent-go test -count=1 -short -v ./...

test-unit: test-short ## Run the database-free test suite in both modules

test-integration: gen-test-certs require-test-db ## Run Control Plane integration tests on PostgreSQL
	@echo "🧪 Running integration tests..."
	@$(RUN_DB_TEST) -v ./tests/integration/...
	@echo "✅ Integration tests passed"

test-tls: gen-test-certs ## Run TLS/mTLS specific tests
	@echo "🔒 Running TLS/mTLS tests..."
	$(GO) -C control-plane-go test -count=1 -v ./internal/tlsconfig/...
	$(GO) -C control-plane-go test -count=1 -v -run '^TestGRPCWithMTLS$$' ./tests/integration
	@echo "✅ TLS/mTLS tests passed"

test-smoke: build test-tls ## Smoke-check Agent startup flags and the Control Plane gRPC transport
	./bin/infra-agent -help

test-all: gen-test-certs require-test-db ## Run all tests (unit + integration)
	@echo "🧪 Running all tests..."
	@$(RUN_DB_TEST) -v ./...
	$(GO) -C infra-agent-go test -count=1 -v ./...
	@echo "✅ All tests passed"

test-coverage: gen-test-certs require-test-db ## Run tests with coverage report
	@echo "📊 Running tests with coverage..."
	@$(RUN_DB_TEST) -coverpkg=./internal/... -coverprofile=../coverage.txt -covermode=atomic ./internal/... ./tests/integration/...
	$(GO) -C control-plane-go tool cover -html=../coverage.txt -o ../coverage.html
	@echo "✅ Coverage report generated: coverage.html"

# Build
build: ## Build control-plane and agent binaries
	@echo "🔨 Building binaries..."
	mkdir -p "$(BIN_DIR)"
	$(GO) -C control-plane-go build $(BUILD_FLAGS) -o "$(abspath $(BIN_DIR))/control-plane$(EXE)" ./cmd/server
	$(GO) -C infra-agent-go build $(BUILD_FLAGS) -o "$(abspath $(BIN_DIR))/infra-agent$(EXE)" ./cmd/agent

.PHONY: release-candidate release-test
release-candidate: ## Build versioned, unsigned artifacts for external review
	bash scripts/release/build.sh

release-test: ## Exercise verification with disposable test credentials
	bash scripts/release/test.sh

# Protocol Buffers
proto: ## Regenerate Go protobuf files for both modules
	bash generate-proto.sh

proto-check: ## Check that the generated protobuf files match the deployed contract
	bash generate-proto.sh --check

# Docker
docker-up: ## Build and start PostgreSQL and Control Plane
	$(COMPOSE) up -d --build --wait
	@echo "✅ Services started"

docker-down: ## Stop all services
	$(COMPOSE) down
	@echo "✅ Services stopped"

docker-logs: ## Show logs from all services
	$(COMPOSE) logs -f

docker-rebuild: ## Rebuild and restart control-plane
	$(COMPOSE) up -d --build --wait control-plane
	@echo "✅ Control plane rebuilt and restarted"

# Cleanup
clean: ## Clean build artifacts and test data
	rm -rf bin/
	rm -f coverage.txt coverage.html
	@echo "✅ Cleaned build artifacts"

clean-certs: ## Remove test certificates
	rm -rf control-plane-go/testdata/certs/ca/*.pem
	rm -rf control-plane-go/testdata/certs/server/*.pem
	rm -rf control-plane-go/testdata/certs/client/*.pem
	@echo "✅ Test certificates removed"

.PHONY: check-skills
check-skills: ## Check repository Codex skills and invalid fixtures
	python3 .github/scripts/check-skills.py
	python3 .github/scripts/test-skills.py
