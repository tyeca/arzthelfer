# Short commands for development. Run `make help`.
.PHONY: help test test-integration lint vuln web dev dev-down

help:
	@echo "make test              Go unit tests"
	@echo "make test-integration  Go tests incl. PostgreSQL/Redis (needs 'make dev' running)"
	@echo "make lint              golangci-lint (incl. gosec)"
	@echo "make vuln              govulncheck"
	@echo "make web               web panel: lint, typecheck, tests, build"
	@echo "make dev / dev-down    start / stop the local stack (docker compose)"

test:
	go test -race ./...

test-integration:
	TEST_DATABASE_URL=postgres://postgres:dev-admin-password@localhost:5432/postgres?sslmode=disable \
	TEST_REDIS_URL=redis://:dev-redis-password@localhost:6379/15 \
	go test -race -count=1 ./...

lint:
	golangci-lint run ./...

vuln:
	govulncheck ./...

web:
	cd apps/web && npm ci && npm run lint && npm run typecheck && npm test && npm run build

dev:
	docker compose -f deploy/docker-compose.dev.yml up -d --build

dev-down:
	docker compose -f deploy/docker-compose.dev.yml down
