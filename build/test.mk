# Shared API-service policy. Native execution is intentional: race requires CGO.
TEST_TIMEOUT ?= 5m
TEST_TAGS ?=
COVERAGE_SUITE ?= unit
COVERAGE_SCRIPT ?= ../../scripts/coverage-go.sh
export TEST_TIMEOUT

.PHONY: test coverage coverage-integration
test:
	env -u AUTH_SERVICE_TEST_DATABASE_URL GOWORK=off go test -race -count=1 -timeout=$(TEST_TIMEOUT) $(if $(TEST_TAGS),-tags=$(TEST_TAGS)) ./...

coverage:
	bash $(COVERAGE_SCRIPT) "$(CURDIR)" $(COVERAGE_SUITE)

coverage-integration:
	bash $(COVERAGE_SCRIPT) "$(CURDIR)" integration
