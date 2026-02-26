.PHONY: run build migrate docker-up docker-down docker-logs test lint tidy

# ── Development ───────────────────────────────────────────────────────────────

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

# Run the DynamoDB table migration (idempotent — safe to run multiple times)
migrate:
	go run ./cmd/migrate

# ── Docker ────────────────────────────────────────────────────────────────────

docker-up:
	docker-compose up -d
	@echo "DynamoDB Local  → http://localhost:8000"
	@echo "DynamoDB Admin  → http://localhost:8001"

docker-down:
	docker-compose down

docker-logs:
	docker-compose logs -f

# ── Quality ───────────────────────────────────────────────────────────────────

test:
	go test -race -cover ./...

lint:
	golangci-lint run ./...

tidy:
	go mod tidy

# ── Convenience ───────────────────────────────────────────────────────────────

# Spin up infra, create table, then start the API — one command for new devs
dev: docker-up
	@echo "Waiting for DynamoDB Local to be ready..."
	@sleep 2
	$(MAKE) migrate
	$(MAKE) run
