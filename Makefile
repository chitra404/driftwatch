BINARY  := driftwatch
VERSION ?= v1
LDFLAGS := -s -w -X github.com/chitra404/driftwatch/internal/cli.version=$(VERSION)

.PHONY: all build test vet fmt fmt-check policy-test check-example e2e image docker cover clean

all: fmt-check vet test build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/driftwatch

test:
	go test -race -cover ./...

cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	test -z "$$(gofmt -l cmd internal)"

# Rego unit tests + fixture expectations (needs conftest)
policy-test:
	conftest verify --policy policy
	conftest test testdata/plans/plan-clean.json testdata/plans/plan-safe.json testdata/plans/plan-drift.json --policy policy
	! conftest test testdata/plans/plan-delete.json --policy policy >/dev/null 2>&1
	! conftest test testdata/plans/plan-replace.json --policy policy >/dev/null 2>&1
	! conftest test testdata/plans/plan-path-escape.json --policy policy >/dev/null 2>&1
	@echo "Policy tests OK"

# Run the full pipeline on the example (needs terraform + conftest)
check-example: build
	./$(BINARY) check -dir examples/terraform

# Full baseline -> drift -> remediate -> denial test (needs terraform + conftest)
e2e:
	scripts/e2e-drift-test.sh

CONTAINER_ENGINE ?= docker

image:
	$(CONTAINER_ENGINE) build -t driftwatch:$(VERSION) --build-arg VERSION=$(VERSION) .

docker: image

clean:
	rm -f $(BINARY)
	rm -rf .driftwatch coverage.out
