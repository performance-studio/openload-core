.PHONY: help build run test clean

help:
	@echo "Available commands:"
	@echo "  make build  - Build the analytics API"
	@echo "  make run    - Run the analytics API"
	@echo "  make test   - Run unit tests"
	@echo "  make tidy   - Refresh go.mod/go.sum"
	@echo "  make clean  - Clean build artifacts"

build:
	@echo "Building openload backend..."
	go build -o bin/openload-backend ./cmd/openload

run:
	@echo "Running openload backend..."
	go run ./cmd/openload

test:
	@echo "Running tests..."
	go test ./...

tidy:
	@echo "Tidying module dependencies..."
	go mod tidy

clean:
	@echo "Cleaning up..."
	rm -rf bin/
	go clean
