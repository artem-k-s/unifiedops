.PHONY: build run test clean docker

build:
	@echo "Building Control Plane..."
	go build -o bin/control-plane cmd/server/main.go

run:
	@echo "Running Control Plane..."
	go run cmd/server/main.go

test:
	@echo "Running tests..."
	go test -v ./...

clean:
	@echo "Cleaning..."
	rm -rf bin/

docker:
	@echo "Building Docker image..."
	docker build -t ai-devops/control-plane:latest .

deps:
	@echo "Downloading dependencies..."
	go mod download
	go mod tidy

proto:
	@echo "Generating Protocol Buffers..."
	protoc --go_out=. --go-grpc_out=. api/proto/*.proto
