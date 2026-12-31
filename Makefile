VERSION ?= 0.2.0
LDFLAGS := -s -w
DIST := dist

.PHONY: all build-web build build-agent test vet package clean demo

all: build-web build build-agent

build-web:
	cd web && pnpm install --frozen-lockfile || (cd web && pnpm install)
	cd web && pnpm run build
	rm -rf internal/api/webdist/*
	cp -r web/dist/. internal/api/webdist/

build: build-web
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/linklab ./cmd/linklab

build-agent:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/linklab-agent ./cmd/linklab-agent

vet:
	go vet ./...

test:
	go test -race ./...
	cd web && pnpm run test && pnpm run typecheck

demo: build
	./bin/linklab serve --demo --listen 127.0.0.1:8420 --data-dir ./tmp/demo-data

package: build-web
	rm -rf $(DIST)
	mkdir -p $(DIST)
	@for arch in amd64 arm64; do \
		dir="$(DIST)/linklab-$(VERSION)-linux-$$arch"; \
		mkdir -p "$$dir/deploy"; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o "$$dir/linklab" ./cmd/linklab; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o "$$dir/linklab-agent" ./cmd/linklab-agent; \
		cp LICENSE THIRD_PARTY_NOTICES.md README.md README.zh-CN.md "$$dir/"; \
		cp -r deploy/* "$$dir/deploy/"; \
		tar -C $(DIST) --sort=name --owner=0 --group=0 --numeric-owner --mtime='2026-01-01 00:00:00Z' -cf "$$dir.tar" "linklab-$(VERSION)-linux-$$arch"; \
		gzip -n -9 "$$dir.tar"; \
		rm -rf "$$dir"; \
		echo "Packaged $$dir.tar.gz"; \
	done
	cd $(DIST) && sha256sum linklab-$(VERSION)-linux-*.tar.gz > SHA256SUMS
	cat $(DIST)/SHA256SUMS

clean:
	rm -rf bin dist tmp web/dist
