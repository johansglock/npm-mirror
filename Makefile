.PHONY: help build run-server run-sync test docker-up docker-down clean init-db

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build both binaries
	@echo "Building binaries..."
	go build -o bin/registry-server ./cmd/registry-server
	go build -o bin/npm-sync ./cmd/npm-sync
	@echo "Build complete!"

run-server: ## Run the registry server locally
	@echo "Starting registry server..."
	go run ./cmd/registry-server/main.go

run-sync: ## Run sync CLI (usage: make run-sync ARGS="sync --package express")
	go run ./cmd/npm-sync/main.go $(ARGS)

test: ## Run tests
	go test -v ./...

docker-up: ## Start all services with Docker Compose
	docker-compose up -d
	@echo "Waiting for services to be healthy..."
	@sleep 5
	@echo "Services started!"
	@echo "MySQL:  localhost:3306 (user: npm, pass: npmpassword)"
	@echo "MinIO:  localhost:9000 (API), localhost:9001 (Console)"
	@echo "        Access: minioadmin / minioadmin"

docker-down: ## Stop all services
	docker-compose down

docker-clean: ## Stop services and remove volumes
	docker-compose down -v

docker-logs: ## Show docker logs
	docker-compose logs -f

init-db: ## Initialize database schema
	@echo "Initializing database..."
	mysql -h localhost -u npm -pnpmpassword npm_mirror < mysql/schema.sql
	@echo "Database initialized!"

sync-express: ## Example: Sync express package
	go run ./cmd/npm-sync/main.go sync --package express --version 4.18.2

sync-lodash: ## Example: Sync lodash package (all versions)
	go run ./cmd/npm-sync/main.go sync --package lodash

list-packages: ## List synced packages
	go run ./cmd/npm-sync/main.go list

clean: ## Clean build artifacts
	rm -rf bin/
	go clean

fmt: ## Format code
	go fmt ./...

lint: ## Run linter
	golangci-lint run

deps: ## Download dependencies
	go mod download
	go mod tidy

# Development workflow
dev-setup: docker-up ## Setup development environment
	@echo "Waiting for MySQL to be ready..."
	@sleep 10
	@echo "Development environment ready!"

dev-test: dev-setup sync-express ## Setup and test with express package
	@echo "Testing registry..."
	curl http://localhost:4000/health
	@echo "\n\nTesting package fetch..."
	curl http://localhost:4000/express | jq .

# Build Docker images
docker-build: ## Build Docker images
	docker build -f Dockerfile.registry -t npm-mirror-registry:latest .
	docker build -f Dockerfile.sync -t npm-mirror-sync:latest .

# Database helpers
db-shell: ## Open MySQL shell
	mysql -h localhost -u npm -pnpmpassword npm_mirror

db-stats: ## Show database statistics
	go run ./cmd/npm-sync/main.go list
