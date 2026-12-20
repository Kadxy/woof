VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  = -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build test install clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/woof ./cmd/woof

test:
	go test -v ./...

install: build
	install -d /usr/local/bin
	install -m 0755 bin/woof /usr/local/bin/woof

clean:
	rm -rf bin dist woof
