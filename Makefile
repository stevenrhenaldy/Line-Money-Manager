.PHONY: up down backend-run backend-migrate backend-seed backend-richmenu backend-reindex frontend-dev frontend-build test-unit test-integration

up:
	docker compose up -d postgres redis meilisearch

down:
	docker compose down

backend-run:
	cd backend && go run ./cmd/server

backend-migrate:
	cd backend && go run ./cmd/cli migrate up

backend-seed:
	cd backend && go run ./cmd/cli seed

backend-richmenu:
	cd backend && go run ./cmd/cli richmenu:sync

backend-reindex:
	cd backend && go run ./cmd/cli search:reindex

frontend-dev:
	cd frontend && npm run dev

frontend-build:
	cd frontend && npm run build

test-unit:
	cd backend && go vet ./... && go test -v ./...

test-integration:
	cd backend && go test -tags=integration -v ./internal/integration/...
