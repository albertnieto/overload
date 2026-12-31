VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PREFIX  ?= /usr/local
GO      ?= go

.PHONY: build install test race lint fmt demo clean

build: ## build ./dist/ol
	$(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o dist/ol ./cmd/ol

install: build ## install to $(PREFIX)/bin
	install -d $(PREFIX)/bin
	install -m 755 dist/ol $(PREFIX)/bin/ol

test: ## run the tests
	$(GO) test ./...

race: ## run the tests with the race detector
	$(GO) test -race ./...

lint: ## gofmt check, go vet, golangci-lint
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "gofmt: run 'make fmt'" && exit 1)
	$(GO) vet ./...
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2 run ./...

fmt: ## format the code
	gofmt -w .

demo: build ## re-record the README GIFs (needs https://github.com/charmbracelet/vhs)
	vhs docs/demo.tape
	vhs docs/disk.tape

clean: ## remove build output
	rm -rf dist
