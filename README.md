# oanquan

Trò chơi dân gian **ô ăn quan** trên web: chơi với máy, mời bạn bằng mã phòng, ghép
trận nhanh, hoặc hai người chơi chung một máy.

A web implementation of the Vietnamese board game *ô ăn quan*. Two players sow
stones around a ring of twelve squares, capture what lies past an empty square, and
try to end with more points once both quan stones are gone. The full rule set,
including the choices this game makes where folk rules differ or stay silent, is in
[`docs/rules.md`](./docs/rules.md).

## Modes

| Mode | How it works |
|---|---|
| Chơi với máy | Against the bot, at Dễ, Vừa or Khó. No clock |
| Mã phòng | Create a room and share its code. Online, with a turn clock and chat |
| Ghép nhanh | Quick match: pairs you with the next person who asks. Online, with a turn clock and chat |
| Cùng máy | Same device: two people take turns on one screen. No clock |

## Stack

The server is authoritative. One Go process owns every rule, and the browser renders
positions and replays the step list the server sends, so no rule exists twice.

```text
SvelteKit SPA  --WebSocket + Protobuf-->  Go server
```

| Component | Choice |
|---|---|
| Frontend | SvelteKit and Svelte 5 in plain JavaScript, `adapter-static` |
| Transport | WebSocket with Protobuf binary frames |
| Backend | Go standard `net/http` and [`coder/websocket`](https://github.com/coder/websocket), no cgo |
| State | In memory. There is no database and there are no accounts |
| Image | One distroless container holding the binary and the built frontend |

[`proto/oanquan/v1/game.proto`](./proto/oanquan/v1/game.proto) is the single source
of truth for every message on the socket. `buf` generates the Go types into
`server/gen/` and the JavaScript types into `web/src/lib/proto/`, and both trees are
committed. The Go tests write binary fixtures into `proto/testdata/`, and the
JavaScript tests decode those same bytes. After a schema or trace change, regenerate
them with `cd server && go test ./internal/wire -update`.

## Development

Requires Go (the version in [`server/go.mod`](./server/go.mod) or newer) and Node 24.
Docker is needed only for the image. `buf` comes from `web/node_modules`, so there is
nothing to install globally.

```sh
cd web && npm ci && cd ..   # once, and after the lockfile changes
make run                    # the Go binary on :8080
make web-dev                # in a second terminal: Vite on :5173, proxying /ws to :8080
```

`make run` serves only the API unless `OANQUAN_WEB_DIR` points at a built frontend.
Every setting is listed in [`docs/deployment.md`](./docs/deployment.md).

`make help` lists the targets. Each one is a thin wrapper, so nothing depends on
having `make`:

```sh
# proto (needs web dependencies)
web/node_modules/.bin/buf generate

# proto-check
web/node_modules/.bin/buf generate
web/node_modules/.bin/buf lint
git add --intent-to-add -- server/gen web/src/lib/proto
git diff --exit-code -- server/gen web/src/lib/proto

# server
cd server && CGO_ENABLED=0 go build -ldflags "-X main.version=$(git describe --tags --always --dirty)" -o ../oanquan-server ./cmd/oanquan-server

# image
docker build --build-arg VERSION="$(git describe --tags --always --dirty)" -t oanquan:latest .

# web
cd web && npm ci && npm run build

# web-dev
cd web && npm run dev

# web-lint
cd web && npm run lint

# lint
cd server && gofmt -l .     # must print nothing
cd server && go vet ./...
cd server && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run
cd server && go run golang.org/x/vuln/cmd/govulncheck@latest ./...
cd web && npm run lint

# test-go
cd server && go vet ./...
cd server && go test ./... -race -short
cd server && go test ./internal/rules ./internal/bot

# test-web
cd web && npm run check && npm test

# test-e2e
cd web && npm run test:e2e

# run
./oanquan-server

# clean
rm -f oanquan-server oanquan-server.exe
rm -rf web/build web/.svelte-kit
```

## Testing

| Command | What it covers |
|---|---|
| `make test-go` | The rules engine with its worked positions and simulated games, the bot, the wire contract and the WebSocket server |
| `make test-web` | svelte-check, and Vitest for the store, replay, components and the cross-language fixtures |
| `make test-e2e` | Real browsers against the real binary, in every mode. Run `cd web && npx playwright install chromium` once first |
| `make lint` | gofmt, `go vet`, golangci-lint, govulncheck and ESLint |
| `make proto-check` | Schema lint, and no drift in the generated code |

`make test-go` runs the race detector with `-short`, then the full counts for rules
and the bot without it, because the strength test and the simulation would pass Go's
default package timeout under the race detector.

## Deployment

One container image carries the binary and the built frontend, and
[`compose.yml`](./compose.yml) builds it for a reverse proxy on the compose network.
See [`docs/deployment.md`](./docs/deployment.md) for configuration, proxy settings and
what a restart costs.

```sh
make image
docker run -p 8080:8080 oanquan:latest
```

## License

[Apache-2.0](./LICENSE). See [`NOTICE`](./NOTICE).

Images and fonts have their own sources and licences, including AI-generated images and
a font under the SIL OFL 1.1: see [`web/static/art/ATTRIBUTION.md`](./web/static/art/ATTRIBUTION.md).
