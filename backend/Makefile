.PHONY: generate test build run migrate bootstrap

generate:
	go tool sqlc generate

test:
	go test -race ./...

build:
	go build ./...

run:
	go run ./cmd/api

migrate:
	go run ./cmd/migrate up

bootstrap:
	go run ./cmd/bootstrap -email=$(EMAIL)
