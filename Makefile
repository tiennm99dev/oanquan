# oanquan: build targets.
#
# Every target has a raw equivalent documented in README.md, so contributors
# without `make` (notably on Windows) are never blocked.

SERVER_BIN := oanquan-server

# buf is a dev dependency in web/package.json, so no contributor installs it
# globally.
BUF := web/node_modules/.bin/buf

# What GET /version answers and what the startup log line carries. "dev" when
# there is no tag and no git history at all (a shallow clone, an extracted
# tarball), the same fallback -ldflags leaves unstamped Go code with anyway.
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: help proto proto-check server image web web-dev web-lint lint test test-go test-web test-e2e run clean

help:
	@echo "proto       regenerate the Go and JS wire types from proto/"
	@echo "proto-check lint the schema and verify the committed output is in sync"
	@echo "server      build the Go server binary, stamped with VERSION"
	@echo "image       build the container image, stamped with VERSION"
	@echo "web         build the SvelteKit frontend"
	@echo "web-dev     run the frontend dev server, proxying /ws to a local server"
	@echo "web-lint    lint the frontend"
	@echo "lint        run gofmt, go vet, golangci-lint, govulncheck and ESLint"
	@echo "test        run the Go and web tests"
	@echo "test-go     run go vet, the short tests under -race, then the full rules and bot counts"
	@echo "test-web    run svelte-check and Vitest"
	@echo "test-e2e    run the Playwright suite"
	@echo "run         build and run the server locally"
	@echo "clean       remove build artifacts"

# Regenerates both targets from proto/oanquan/v1/game.proto. buf and the two
# code generators come from web/package.json and server/go.mod's tool directive,
# so there is nothing to install globally. Generated code is committed, so
# building and running the project never requires this target.
proto: web/node_modules
	$(BUF) generate

# The local equivalent of proto.yml: the schema is well-formed, and the
# committed generated trees match what the schema currently produces.
# --intent-to-add makes a newly emitted file visible: git diff alone ignores
# untracked files and would call an incomplete committed tree clean.
proto-check: proto
	$(BUF) lint
	git add --intent-to-add -- server/gen web/src/lib/proto
	git diff --exit-code -- server/gen web/src/lib/proto

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	@touch web/node_modules

server:
	cd server && CGO_ENABLED=0 go build -ldflags "-X main.version=$(VERSION)" -o ../$(SERVER_BIN) ./cmd/oanquan-server

# The Dockerfile cannot run git describe itself, because .dockerignore keeps .git
# out of the build context so a stale copy never ships. This is the one place
# VERSION reaches it, as a build-arg.
image:
	docker build --build-arg VERSION=$(VERSION) -t oanquan:$(VERSION) -t oanquan:latest .

web: web/node_modules
	cd web && npm run build

# Vite serves the UI and proxies /ws to the Go binary on :8080, so the client
# resolves its socket from its own origin in dev exactly as it does in
# production. Run `make run` alongside this.
web-dev: web/node_modules
	cd web && npm run dev

web-lint: web/node_modules
	cd web && npm run lint

# golangci-lint and govulncheck run through `go run`, so neither needs a global
# install.
lint: web/node_modules
	@cd server && unformatted="$$(gofmt -l .)" && if [ -n "$$unformatted" ]; then echo "gofmt needed on:" >&2; echo "$$unformatted" >&2; exit 1; fi
	cd server && go vet ./...
	cd server && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run
	cd server && go run golang.org/x/vuln/cmd/govulncheck@latest ./...
	cd web && npm run lint

test: test-go test-web

# The second run has no race detector because it would put the strength test and
# the simulation over Go's default package timeout.
test-go:
	cd server && go vet ./...
	cd server && go test ./... -race -short
	cd server && go test ./internal/rules ./internal/bot

# npm test builds before it runs: the bundle check reads the built output, and
# a stale build would let it pass over code that no longer exists.
test-web: web/node_modules
	cd web && npm run check && npm test

test-e2e: web/node_modules server
	cd web && npm run test:e2e

run: server
	./$(SERVER_BIN)

clean:
	rm -f $(SERVER_BIN) $(SERVER_BIN).exe
	rm -rf web/build web/.svelte-kit
