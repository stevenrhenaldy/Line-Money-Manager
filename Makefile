.PHONY: up down backend-run backend-migrate backend-seed backend-richmenu backend-richmenu-relink backend-reindex frontend-dev frontend-check frontend-test frontend-build test-unit test-integration backup backup-restore

up:
	docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres redis meilisearch

down:
	docker compose -f docker-compose.yml -f docker-compose.dev.yml down

backend-run:
	cd backend && go run ./cmd/server

backend-migrate:
	cd backend && go run ./cmd/cli migrate up

backend-seed:
	cd backend && go run ./cmd/cli seed

backend-richmenu:
	cd backend && go run ./cmd/cli richmenu:sync

backend-richmenu-relink:
	cd backend && go run ./cmd/cli richmenu:relink

backend-reindex:
	cd backend && go run ./cmd/cli search:reindex

frontend-dev:
	cd frontend && npm run dev

frontend-check:
	cd frontend && npm run check

frontend-test:
	cd frontend && npm test

frontend-build:
	cd frontend && npm run build

test-unit:
	cd backend && go vet ./... && go test -v ./...

test-integration:
	cd backend && go test -tags=integration -v ./internal/integration/...

backup:
	./scripts/backup-postgres.sh

backup-restore:
	@if [ -z "$(FILE)" ]; then \
		echo "Usage: make backup-restore FILE=backups/money_manager_YYYYMMDD_HHMMSS.sql.gz"; \
		exit 1; \
	fi
	@if [ ! -f "$(FILE)" ]; then \
		echo "Error: backup file not found: $(FILE)" >&2; \
		exit 1; \
	fi
	gunzip -c "$(FILE)" | docker compose exec -T postgres psql -U $${DB_USER:-postgres} -d $${DB_NAME:-money_manager}
