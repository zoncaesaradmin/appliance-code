.PHONY: build test lint coverage clean

build:
	GOWORK=off go test -run '^$$' ./...

COVERAGE_SCRIPT := ../../../scripts/coverage-go.sh
include ../../../build/test.mk

lint:
	GOWORK=off go vet ./...

clean:
	rm -f coverage.out
