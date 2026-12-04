.PHONY: help test test-short test-unit test-integration test-tls test-all test-coverage test-db-up test-db-down test-db-status gen-test-certs

TEST_DB_URL = $${TEST_DATABASE_URL:-postgresql://aidevops:$$(docker compose -f go-deployment/docker-compose.yml exec -T postgres-test printenv POSTGRES_PASSWORD)@localhost:5434/aidevops_test}

help: ## Show this help message
	@echo "AI-DevOps Platform - Makefile Commands"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# Test Database Management
test-db-up: ## Start test database (PostgreSQL on port 5434)
	cd go-deployment && docker compose --profile test up -d --wait postgres-test
	@echo "✅ Test database ready on localhost:5434"

test-db-down: ## Stop test database
	cd go-deployment && docker-compose --profile test down postgres-test
	@echo "✅ Test database stopped"

test-db-status: ## Check test database status
	cd go-deployment && docker-compose --profile test ps postgres-test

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
	@TEST_DATABASE_URL="$(TEST_DB_URL)" go -C control-plane-go test -v ./tests/integration/...
	@echo "✅ Integration tests passed"

test-tls: gen-test-certs ## Run TLS/mTLS specific tests
	@echo "🔒 Running TLS/mTLS tests..."
	go -C control-plane-go test -v ./internal/tlsconfig/...
	go -C control-plane-go test -v -run TestGRPCWithMTLS ./tests/integration
	@echo "✅ TLS/mTLS tests passed"

test-all: gen-test-certs test-db-up ## Run all tests (unit + integration)
	@echo "🧪 Running all tests..."
	@TEST_DATABASE_URL="$(TEST_DB_URL)" go -C control-plane-go test -p 1 -v ./...
	go -C infra-agent-go test -v ./...
	@echo "✅ All tests passed"

test-coverage: gen-test-certs test-db-up ## Run tests with coverage report
	@echo "📊 Running tests with coverage..."
	@TEST_DATABASE_URL="$(TEST_DB_URL)" go -C control-plane-go test -p 1 -coverprofile=../coverage.txt -covermode=atomic ./internal/... ./tests/integration/...
	go tool cover -html=coverage.txt -o coverage.html
	@echo "✅ Coverage report generated: coverage.html"

# Build
build: ## Build control-plane and agent binaries
	@echo "🔨 Building binaries..."
	cd control-plane-go && go build -o ../bin/control-plane ./cmd/server
	cd infra-agent-go && go build -o ../bin/infra-agent ./cmd/agent
	@echo "✅ Binaries built in bin/"

# Docker
docker-up: ## Start all services (production)
	cd go-deployment && docker-compose up -d
	@echo "✅ Services started"

docker-down: ## Stop all services
	cd go-deployment && docker-compose down
	@echo "✅ Services stopped"

docker-logs: ## Show logs from all services
	cd go-deployment && docker-compose logs -f

docker-rebuild: ## Rebuild and restart control-plane
	cd go-deployment && docker-compose stop control-plane
	cd go-deployment && docker-compose build --no-cache control-plane
	cd go-deployment && docker-compose up -d control-plane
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
