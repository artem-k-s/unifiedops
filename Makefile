.PHONY: help test test-short test-unit test-integration test-tls test-all test-coverage test-db-up test-db-down test-db-status gen-test-certs

COMPOSE = docker compose -f go-deployment/docker-compose.yml
RUN_DB_TEST = if [ -z "$$TEST_DATABASE_URL" ]; then \
  PGPASSWORD=$$($(COMPOSE) exec -T postgres-test printenv POSTGRES_PASSWORD) || exit 1; \
  address=$$($(COMPOSE) port postgres-test 5432) || exit 1; \
  export PGPASSWORD TEST_DATABASE_URL="postgresql://aidevops@$$address/aidevops_test?sslmode=disable"; \
fi; go -C control-plane-go test

help: ## Show this help message
	@echo "UnifiedOps - Makefile Commands"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# Test Database Management
test-db-up: ## Start test database (PostgreSQL on port 5434)
	$(COMPOSE) --profile test up -d --build --wait postgres-test
	$(COMPOSE) port postgres-test 5432

test-db-down: ## Stop test database
	$(COMPOSE) --profile test stop postgres-test
	@echo "✅ Test database stopped"

test-db-status: ## Check test database status
	$(COMPOSE) --profile test ps postgres-test

# Certificate Generation
gen-test-certs: ## Generate test certificates for TLS/mTLS tests
	@echo "🔐 Generating test certificates..."
	cd control-plane-go/testdata && bash generate-test-certs.sh
	@echo "✅ Test certificates generated"

# Testing
test: test-all

test-short: gen-test-certs ## Run fast tests (no database)
	@echo "🧪 Running short tests..."
	go -C control-plane-go test -short -v ./...
	go -C infra-agent-go test -short -v ./...

test-unit: gen-test-certs ## Run unit tests (no database)
	@echo "🧪 Running unit tests..."
	go -C control-plane-go test -v ./internal/tlsconfig/...
	@echo "✅ Unit tests passed"

test-integration: gen-test-certs test-db-up ## Run integration tests (requires test database)
	@echo "🧪 Running integration tests..."
	@$(RUN_DB_TEST) -v ./tests/integration/...
	@echo "✅ Integration tests passed"

test-tls: gen-test-certs ## Run TLS/mTLS specific tests
	@echo "🔒 Running TLS/mTLS tests..."
	go -C control-plane-go test -v ./internal/tlsconfig/...
	go -C control-plane-go test -v -run TestGRPCWithMTLS ./tests/integration
	@echo "✅ TLS/mTLS tests passed"

test-all: gen-test-certs test-db-up ## Run all tests (unit + integration)
	@echo "🧪 Running all tests..."
	@$(RUN_DB_TEST) -p 1 -v ./...
	go -C infra-agent-go test -v ./...
	@echo "✅ All tests passed"

test-coverage: gen-test-certs test-db-up ## Run tests with coverage report
	@echo "📊 Running tests with coverage..."
	@$(RUN_DB_TEST) -p 1 -coverprofile=../coverage.txt -covermode=atomic ./internal/... ./tests/integration/...
	go tool cover -html=coverage.txt -o coverage.html
	@echo "✅ Coverage report generated: coverage.html"

# Build
build: ## Build control-plane and agent binaries
	@echo "🔨 Building binaries..."
	cd control-plane-go && go build -o ../bin/control-plane ./cmd/server
	cd infra-agent-go && go build -o ../bin/infra-agent ./cmd/agent
	@echo "✅ Binaries built in bin/"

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
