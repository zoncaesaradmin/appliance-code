.PHONY: build test lint verify clean

build:
	go build ./...

test:
	go test -race ./...

lint:
	go vet ./...
	@test -z "$(gofmt -l .)" || { echo "unitlocator SDK contains unformatted Go files" >&2; exit 1; }

verify: lint test

clean:
	rm -f coverage.out
