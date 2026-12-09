.PHONY: build run test-db test lint fmt hooks scan-secrets

VERSION ?= dev
TEST_DB_URL ?= postgres://memi:memi@localhost:55432/memi?sslmode=disable

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/memi ./cmd/memi

run:
	go run ./cmd/memi serve

# Start (idempotently) a throwaway PostgreSQL for the test suite.
test-db:
	@./scripts/test-db.sh
	@echo "test database ready: $(TEST_DB_URL)"

test:
	MEMI_TEST_DATABASE_URL=$(TEST_DB_URL) go test -race -timeout 300s ./...

lint:
	gofmt -l .
	go vet ./...

fmt:
	gofmt -w .

hooks:
	git config core.hooksPath .githooks

scan-secrets:
	./scripts/scan-secrets.sh --all
