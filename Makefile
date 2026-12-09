BINARY  := console
BIN_DIR := bin
GO      ?= go

.PHONY: all build test vet lint fmt run seed check clean

all: build

build:
	$(GO) build -o $(BIN_DIR)/$(BINARY) ./cmd/console

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

lint: vet
	@files="$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))"; \
	if [ -n "$$files" ]; then echo "gofmt needed:"; echo "$$files"; exit 1; fi

run:
	$(GO) run ./cmd/console

seed:
	$(GO) run ./cmd/console seed

check:
	$(GO) run ./cmd/console --check

clean:
	rm -rf $(BIN_DIR)
