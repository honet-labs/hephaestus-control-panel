.PHONY: dev build run test lint fmt typecheck verify docker-up docker-down clean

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
verify: fmt lint test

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
