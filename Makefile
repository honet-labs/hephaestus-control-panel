.PHONY: dev dev-backend dev-frontend build run test lint fmt verify docker-up docker-down clean

# Backend + frontend dev servers with PostgreSQL from compose. Ctrl-C stops both.
# No seed users ship with the app: on a fresh database the panel shows first-run
# setup and you create the admin account there.
dev: .env
	docker compose up -d database
	@set -a; . ./.env; set +a; ( cd web && npm run dev ) & go run ./cmd/server & wait

.env:
	@echo "Missing .env. Copy .env.example and set APP_ENCRYPTION_KEY (openssl rand -hex 32)." >&2; exit 1

# Run backend development server
dev-backend:
	go run ./cmd/server

# Run frontend development server
dev-frontend:
	cd web && npm run dev

# Build both frontend and backend
build:
	cd web && npm ci && npm run build
	go build -ldflags="-w -s" -o bin/hephaestus ./cmd/server

# Run application locally
run: build
	./bin/hephaestus

# Format the Go backend
fmt:
	gofmt -w ./cmd ./internal

# Lint backend and type-check + format-check frontend
lint:
	go vet ./...
	golangci-lint run ./...
	cd web && npm run typecheck

# Everything CI runs locally
verify: lint test

test:
	go test ./...
	cd web && npm test

# Docker operations
docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

clean:
	rm -rf bin/ web/dist/ logs/*.log
