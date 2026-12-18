-include .env
export

MIGRATIONS_DIR := $(CURDIR)/backend/internal/database/migrations
DB_URL         := postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@postgres:5432/$(POSTGRES_DB)?sslmode=disable
MIGRATE_IMAGE  := migrate/migrate:v4.18.1
MIGRATE        := docker run --rm --network gwx -v $(MIGRATIONS_DIR):/migrations $(MIGRATE_IMAGE) -path=/migrations -database "$(DB_URL)"

.PHONY: up down migrate-up migrate-down migrate-create test load-test

up:
	docker compose up --build -d

down:
	docker compose down

migrate-up:
	$(MIGRATE) up

# Reverts ALL migrations.
migrate-down:
	$(MIGRATE) down -all

migrate-version:
	$(MIGRATE) version

migrate-create:
	@test -n "$(name)" || (echo "usage: make migrate-create name=add_something"; exit 1)
	docker run --rm --user $$(id -u):$$(id -g) -v $(MIGRATIONS_DIR):/migrations $(MIGRATE_IMAGE) create -ext sql -dir /migrations -seq -digits 6 $(name)

test:
	cd backend && go vet ./... && go test ./...

load-test:
	@echo "TODO: load test with vegeta (Step 11)"
