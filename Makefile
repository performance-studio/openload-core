.PHONY: help verify build run test integration tidy clean

help:
	@echo "Available commands:"
	@echo "  make verify - Build, vet, test and the architecture checks"
	@echo "  make build  - Build the analytics API"
	@echo "  make run    - Run the analytics API"
	@echo "  make test   - Run unit tests"
	@echo "  make integration - Build and test the real backend/UI image pair"
	@echo "  make tidy   - Refresh go.mod/go.sum"
	@echo "  make clean  - Clean build artifacts"

# The whole gate. The rules live in Go (tools/checks) so that Linux, macOS and
# Windows run one implementation; scripts/verify.sh and scripts/verify.ps1 are
# just entry points for people who prefer those.
verify:
	@go run ./tools/checks

build:
	@echo "Building openload backend..."
	go build -o bin/openload-backend ./cmd/openload

run:
	@echo "Running openload backend..."
	go run ./cmd/openload

test:
	@echo "Running tests..."
	go test ./...

integration:
	docker build -f deployment/Dockerfile.backend -t openload-core:integration .
	docker build -t openload-ui-reflex:integration $(UI_CONTEXT)
	python3 integration/smoke.py

UI_CONTEXT ?= ../openload-ui-reflex

tidy:
	@echo "Tidying module dependencies..."
	go mod tidy

clean:
	@echo "Cleaning up..."
	rm -rf bin/
	go clean
