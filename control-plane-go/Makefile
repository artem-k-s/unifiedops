.PHONY: build run test test-unit test-short test-integration test-coverage clean docker deps proto help

help:
	@echo "Available targets:"
	@echo "  build            - Build control plane binary"
	@echo "  run              - Run control plane locally"
	@echo "  test             - Run all tests"
	@echo "  test-unit        - Run unit tests"
	@echo "  test-short       - Run short tests (skip DB)"
	@echo "  test-integration - Run integration tests (requires DB)"
	@echo "  test-coverage    - Generate coverage report"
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
	go test -v ./...

test-unit:
	@echo "🧪 Running unit tests..."
	go test -v ./internal/database/... ./internal/auth/...

test-short:
	@echo "🧪 Running short tests (skip DB)..."
	go test -v -short ./internal/...

test-integration:
	@echo "🔗 Running integration tests..."
	@echo "📦 Checking database connection..."
	@docker ps | grep aidevops-postgres-go || (echo "❌ Database not running. Start with: cd ../go-deployment && docker-compose up -d postgres" && exit 1)
	@echo "✅ Database is running"
	go test -v ./tests/integration/...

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
