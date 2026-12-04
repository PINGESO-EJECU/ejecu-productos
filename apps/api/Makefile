.PHONY: migrate-up migrate-down migrate-status test

MIGRATIONS_DIR := db/migrations

migrate-up:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" down

migrate-status:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" status

test:
	go test -coverpkg=./internal/... -coverprofile=../../coverage.out ./internal/...
