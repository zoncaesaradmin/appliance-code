.PHONY: build test lint coverage clean
build:
	GOWORK=off go build ./...
COVERAGE_SCRIPT := ../../../../scripts/coverage-go.sh
include ../../../../build/test.mk
lint:
	GOWORK=off go vet ./...
clean:
	rm -f coverage.out
