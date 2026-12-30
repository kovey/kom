GO ?= go
BIN_DIR ?= bin

.PHONY: build test test-race cover vet lint fmt tidy clean check

build:
	$(GO) build ./...

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

cover:
	@mkdir -p coverage
	$(GO) test ./... -coverprofile=coverage/cover.out
	@$(GO) tool cover -func=coverage/cover.out | tail -1
	@$(GO) tool cover -func=coverage/cover.out | tail -1 | awk '{gsub("%","",$$3); if ($$3+0 < 70) { print "coverage below 70%"; exit 1 }}'

vet:
	$(GO) vet ./...

lint: vet

fmt:
	gofmt -w .

tidy:
	$(GO) mod tidy

check: fmt vet test cover build

clean:
	rm -f coverage/cover.out
	rm -f $(BIN_DIR)/kom
