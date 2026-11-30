BINARY := mindmate
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)

.PHONY: build test vet install clean release-check

build:
	CGO_ENABLED=1 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/mindmate

vet:
	go vet ./...

test:
	go test -v ./...

install: build
	install -m 755 $(BINARY) /usr/local/bin/$(BINARY)

release-check: vet test
	sh -n scripts/install.sh
	CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o /tmp/mindmate-darwin-arm64 ./cmd/mindmate
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o /tmp/mindmate-darwin-amd64 ./cmd/mindmate
	rm -f /tmp/mindmate-darwin-arm64 /tmp/mindmate-darwin-amd64

clean:
	rm -rf $(BINARY) dist/
