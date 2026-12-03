.PHONY: fmt vet test build migrate-up migrate-down migrate-status

fmt:
	go fmt ./...

vet:
	go vet ./...

test:
	go test -v ./...

test-race:
	go test -race -cover ./...

build:
	go build -o bin/qms-api ./cmd/api
	go build -o bin/qms-migrate ./cmd/migrate
	go build -o bin/qms-seed ./cmd/seed

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

migrate-status:
	go run ./cmd/migrate status
