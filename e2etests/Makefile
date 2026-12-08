SHELL := /bin/bash

GO ?= go
COVER_FILE := coverage.out

.PHONY: build test test-local test-integration lint coverage verify clean

build:
	$(GO) build -o /dev/null ./...

test:
	$(GO) test -race ./...

# test-live in controlplane delegates here. Private PostgreSQL and loopback
# production service processes only; never consumes a personal runtime config.
test-local: test-integration

test-integration:
	@command -v initdb >/dev/null || { echo 'initdb is required'; exit 1; }
	@command -v pg_ctl >/dev/null || { echo 'pg_ctl is required'; exit 1; }
	@test "$$(id -u)" != 0 || { echo 'private PostgreSQL tests require a non-root user'; exit 1; }
	GOWORK=off GOPROXY=off $(GO) test -mod=readonly -tags=integration -race -count=1 -timeout=8m ./local/api/...

lint:
	go vet ./...
	@fmt_files="$$(gofmt -l .)"; \
	if [ -n "$$fmt_files" ]; then \
		echo "gofmt found unformatted files:"; echo "$$fmt_files"; exit 1; \
	fi

coverage:
	$(GO) test -race -count=1 -coverprofile=$(COVER_FILE) ./...
	go tool cover -func=$(COVER_FILE)

verify: lint test

clean:
	rm -f "$(COVER_FILE)"
