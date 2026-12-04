.PHONY: build run test test-unit test-short test-integration test-coverage clean docker deps proto test-db-up test-db-down test-db-status help

help:
	@echo "Available targets:"
	@echo "  build            - Build control plane binary"
	@echo "  run              - Run control plane locally"
	@echo "  test             - Run all tests"
	@echo "  test-unit        - Run unit tests"
	@echo "  test-short       - Run short tests (skip DB)"
	@echo "  test-integration - Run integration tests (requires test DB)"
	@echo "  test-coverage    - Generate coverage report"
	@echo "  test-db-up       - Start test database"
	@echo "  test-db-down     - Stop test database"
	@echo "  test-db-status   - Check test database status"
	@echo "  clean            - Clean build artifacts"
	@echo "  docker           - Build Docker image"
	@echo "  deps             - Download dependencies"
	@echo "  proto            - Generate protobuf files"

build:
	@echo "🔨 Building Control Plane..."
	go build -o bin/control-plane cmd/server/main.go

run:
	@echo "🚀 Running Control Plane..."
	go run cmd/server/main.go

test:
	@echo "🧪 Running all tests..."
	go test -p 1 -v ./...

test-unit:
	@echo "🧪 Running unit tests..."
	go test -v ./internal/database/... ./internal/auth/...

test-short:
	@echo "🧪 Running short tests (skip DB)..."
	go test -v -short ./internal/...

test-db-up:
	@echo "🐳 Starting test database..."
	cd ../go-deployment && docker compose --profile test up -d --wait postgres-test
	@echo "✅ Test database is ready on localhost:5434"

test-db-down:
	@echo "🛑 Stopping test database..."
	cd ../go-deployment && docker-compose --profile test down postgres-test

test-db-status:
	@echo "📊 Test database status:"
	@cd ../go-deployment && docker-compose ps postgres-test

test-integration: test-db-up
	@echo "🔗 Running integration tests..."
	@TEST_DATABASE_URL="$${TEST_DATABASE_URL:-postgresql://aidevops:$$(docker compose -f ../go-deployment/docker-compose.yml exec -T postgres-test printenv POSTGRES_PASSWORD)@localhost:5434/aidevops_test}" go test -v ./tests/integration/...

test-coverage:
	@echo "📊 Generating coverage report..."
	go test -coverprofile=coverage.out ./internal/...
	go tool cover -html=coverage.out -o coverage.html
	@echo "📄 Coverage report: coverage.html"

clean:
	@echo "🧹 Cleaning..."
	rm -rf bin/
	rm -f coverage.out coverage.html

docker:
	@echo "🐳 Building Docker image..."
	docker build -t ai-devops/control-plane:latest .

deps:
	@echo "📦 Downloading dependencies..."
	go mod download
	go mod tidy

proto:
	@echo "🔧 Generating Protocol Buffers..."
	protoc --go_out=. --go-grpc_out=. api/proto/*.proto
