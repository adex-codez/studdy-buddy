.PHONY: run migrate-up migrate-down sqlc lint lint-fix

run:
	go run github.com/air-verse/air@v1.61.7

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

sqlc:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.28.0 generate

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...

lint-fix:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --fix ./...
