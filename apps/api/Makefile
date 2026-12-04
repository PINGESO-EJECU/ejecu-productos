.PHONY: migrate-up migrate-down migrate-status test

MIGRATIONS_DIR := db/migrations

migrate-up:
	go run ./cmd/migrate -dir $(MIGRATIONS_DIR) up

migrate-down:
	go run ./cmd/migrate -dir $(MIGRATIONS_DIR) down

migrate-status:
	go run ./cmd/migrate -dir $(MIGRATIONS_DIR) status

test:
	go test -coverpkg=./internal/... -coverprofile=../../coverage.out ./internal/...
