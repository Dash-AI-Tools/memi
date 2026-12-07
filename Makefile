.PHONY: build run test-db test lint fmt

VERSION ?= dev
TEST_DB_URL ?= postgres://memi:memi@localhost:55432/memi?sslmode=disable

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/memi ./cmd/memi

run:
	go run ./cmd/memi serve

# Start (idempotently) a throwaway PostgreSQL for the test suite.
test-db:
	@docker inspect memi-test-pg >/dev/null 2>&1 \
		&& docker start memi-test-pg >/dev/null \
		|| docker run -d --name memi-test-pg -p 55432:5432 \
			-e POSTGRES_USER=memi -e POSTGRES_PASSWORD=memi -e POSTGRES_DB=memi \
			postgres:17-alpine >/dev/null
	@until docker exec memi-test-pg pg_isready -U memi >/dev/null 2>&1; do sleep 1; done
	@echo "test database ready: $(TEST_DB_URL)"

test:
	MEMI_TEST_DATABASE_URL=$(TEST_DB_URL) go test -race -timeout 300s ./...

lint:
	gofmt -l .
	go vet ./...

fmt:
	gofmt -w .
