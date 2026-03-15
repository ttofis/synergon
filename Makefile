.PHONY: build run test test-verbose lint clean docker-build docker-up docker-down docker-logs cli-install cli-build

# Load .env if it exists
ifneq (,$(wildcard ./.env))
	include .env
	export
endif

BINARY    := launcher
CLI_DIR   := cli
IMAGE     := launcher

## build: Build the server binary
build:
	CGO_ENABLED=1 go build -o $(BINARY) .

## run: Build and run the server locally
run: build
	./$(BINARY)

## test: Run all tests
test:
	go test ./...
	cd $(CLI_DIR) && go test ./...

## test-verbose: Run all tests with verbose output
test-verbose:
	go test -v ./...
	cd $(CLI_DIR) && go test -v ./...

## lint: Run go vet on all packages
lint:
	go vet ./...
	cd $(CLI_DIR) && go vet ./...

## clean: Remove build artifacts
clean:
	rm -f $(BINARY)
	rm -f $(CLI_DIR)/$(CLI_DIR)

## docker-build: Build the Docker image
docker-build:
	docker build -t $(IMAGE) .

## docker-up: Build and start services with docker compose
docker-up:
	docker compose up -d --build

## docker-down: Stop services
docker-down:
	docker compose down

## docker-logs: Tail service logs
docker-logs:
	docker compose logs -f

## cli-build: Build the CLI binary
cli-build:
	cd $(CLI_DIR) && go build -o launcher-cli .

## cli-install: Install the CLI to $GOPATH/bin
cli-install:
	cd $(CLI_DIR) && go install .

## help: Show this help
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## //' | column -t -s ':'
