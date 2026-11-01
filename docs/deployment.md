# Deployment

The whole game is one binary. It serves the WebSocket API, the built frontend
and its own health, readiness and version endpoints, and it reads no database.
The supported shape is the container image behind a reverse proxy that
terminates TLS.

## Layout

| Path | What |
|---|---|
| `GET /ws` | The game: Protobuf over binary WebSocket frames |
| `GET /healthz` | Liveness |
| `GET /readyz` | Readiness: 503 while draining |
| `GET /version` | The build's version, as plain text |
| Anything else | The frontend, when `OANQUAN_WEB_DIR` is set. Unknown paths fall back to `index.html`, because deep links are client routes |

The image holds `/app/oanquan-server`, the built frontend in `/app/web`, and
`LICENSE` and `NOTICE`. It is distroless and runs as a non-root user.

Rooms are in memory, so there is no volume to mount and nothing to migrate. The
cost is under [What a restart costs](#what-a-restart-costs).

## Configuration

Every setting is an environment variable with a working default, so the image
runs with nothing set, though behind a proxy `OANQUAN_TRUSTED_PROXIES` is
required in practice and [`compose.yml`](../compose.yml) refuses to start without it.
[`server/cmd/oanquan-server/main.go`](../server/cmd/oanquan-server/main.go) owns these.

| Variable | Default | Meaning |
|---|---|---|
| `OANQUAN_ADDR` | `:8080` | Listen address |
| `OANQUAN_TURN_LIMIT` | `30s` | Turn clock for online games. Bot and same-device games have no clock |
| `OANQUAN_GRACE` | `30s` | How long a disconnected player's seat is held for a reconnect |
| `OANQUAN_ALLOWED_ORIGINS` | *(unset)* | Comma-separated origin allowlist. Unset means same-origin only |
| `OANQUAN_WEB_DIR` | *(unset)* | Built frontend to serve. Unset serves the API alone |
| `OANQUAN_TRUSTED_PROXIES` | *(unset)* | Comma-separated proxy addresses or CIDRs whose `X-Forwarded-For` is believed. Unset keys limiters on the socket peer |
| `OANQUAN_MAX_ROOMS` | `1000` | Ceiling on live rooms; a creator past it is told `server_full` |
| `OANQUAN_MAX_CONNECTIONS` | `2000` | Ceiling on open WebSockets; the next upgrade gets HTTP 503 |
| `OANQUAN_MAX_CONNECTIONS_PER_IP` | `30` with trusted proxies, otherwise off | Ceiling on open WebSockets from one address. `0` means this default |
| `OANQUAN_DEBUG_ADDR` | *(unset)* | Separate listen address for `GET /debug/vars` (expvar counters) |
| `OANQUAN_DRAIN_TIMEOUT` | `0s` | How long a shutdown waits for running games; see [Draining](#draining) |
| `OANQUAN_ANIMATION_SCALE` | `1` | Multiplies sowing animation time, from 0 to 1. The end-to-end suite lowers it so games finish quickly |

The image sets `OANQUAN_ADDR` and `OANQUAN_WEB_DIR`.

Leave `OANQUAN_ALLOWED_ORIGINS` unset when the binary serves the frontend, which
is the normal case. An allowlist that is too wide lets any page open a socket as
one of your players.

Keep `OANQUAN_DEBUG_ADDR` off public interfaces and shared container networks.
expvar also publishes the command line and memory statistics, which is why it has
its own address.

## The image

```sh
make image
docker run -p 8080:8080 oanquan:latest
```

`make image` stamps the image with `git describe`, which `GET /version` then
reports. `.dockerignore` keeps `.git` out of the build context so a stale copy
never ships, so a plain `docker build .` reports `dev`.

[`compose.yml`](../compose.yml) builds the same image, publishes no host port and
expects a reverse proxy on the compose network. It runs the container read-only
with no capabilities, under memory, CPU and process limits, and sets `GOMEMLIMIT`
to match. Raise `mem_limit` and `GOMEMLIMIT` together.

[`ci.yml`](../.github/workflows/ci.yml) publishes `ghcr.io/tiennm99dev/oanquan`
for `linux/amd64` and `linux/arm64` once its tests pass: `:latest` on pushes to
`main` and version tags, and a moving major such as `:1` on version tags. Publishing
is not deploying, and no host pulls this image automatically.

## Behind a reverse proxy

The socket is a normal HTTP upgrade, and three proxy settings are easy to get
wrong:

- **Forward the upgrade.** Without `Upgrade` and `Connection`, the handshake fails
  and the page never connects.
- **Set a read timeout longer than the server's keepalive ping**
  ([`session.go`](../server/internal/wsapi/session.go)). A shorter one cuts players
  off mid-game, and looks like a client bug because the server logs a clean close.
- **Turn response buffering off.** A proxy that buffers holds frames back, and the
  board and clock lag behind the server.

nginx:

```nginx
server {
    server_name <app>.example.com;

    location /ws {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_read_timeout 120s;
        proxy_send_timeout 120s;
        proxy_buffering off;
    }

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

Caddy forwards upgrades and streams by default:

```caddy
<app>.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

### The client's own address

Rate limits key on the client's address, which is the socket peer by default.
Behind a proxy, every player therefore shares one bucket, and one client guessing
room codes spends everybody's join budget. Name the proxy in
`OANQUAN_TRUSTED_PROXIES` to fix that. Never list a range the public can connect
from, because that lets a client pick its own limiter key, and check that the proxy
appends to `X-Forwarded-For` rather than passing the client's header through. The
server logs one warning when a request arrives with that header from a peer it does
not trust.

Trust every hop. When a CDN or a tunnel sits in front of the proxy, walk the header
from the right and every address that is not trusted ends the walk, so an untrusted
edge address becomes the client, and all of that edge's players share one limit.
List the edge's ranges too, and have the outer hop append the real client.

A trusted proxy also turns on `OANQUAN_MAX_CONNECTIONS_PER_IP` at 30. Without a real
client address, a cap seats the first few players and refuses the rest, so it stays
off until then.

## What one address can hold

The limits that key on the client's address, and what each answers:

| Limit | Value | Past it |
|---|---|---|
| New sockets | 10 a second, burst 60 | HTTP 429 |
| Open sockets | See `OANQUAN_MAX_CONNECTIONS_PER_IP` | HTTP 503 |
| Rooms opened | 0.5 a second, burst 30 | `too_many_rooms` |
| Rooms live at once | 100 | `too_many_rooms` |
| Room joins | 5 a second, burst 20 | `too_many_attempts` |

A socket with no seat and no place in the quick-match queue is closed after 10
minutes with `session_idle`. Asking for a game opens a new one.

These bound messages, not wire frames, so a client sending empty WebSocket
continuation frames is not throttled by them. If that matters, set a byte rate limit
at the proxy.

## How long a room lives

A lobby closes after 10 minutes with no change to its seats or readiness, and a bot
or same-device room after 30 minutes with no accepted move. Chat does not count, even
with two players talking: one line every nine minutes would otherwise hold a room for
the life of the process. Players see `room_idle_closed`, and the room and its chat are
gone.

A finished bot or same-device room stays open until the last move has finished
replaying and any open reconnect window has run out, so a reload can still read the
result. Leaving or starting another game closes it at once. Every seat keeps the last
result until the next game, and each resume into the room shows it again.

## Health

`/healthz` never moves during a drain, because the process is still correctly
finishing the games it has. `/readyz` does. Point a load balancer's "stop sending
traffic" check at `/readyz` and its "restart me" check at `/healthz`.

The image has no `curl` or `wget`, so its `HEALTHCHECK` runs the binary itself:
`oanquan-server -healthcheck` probes `/healthz` on `OANQUAN_ADDR` and exits 0 or 1.
A dashboard health check that runs `curl` inside the container cannot pass against
this image.

Neither check proves the proxy forwards upgrades. After a deploy, start a game
against the bot.

## Draining

`SIGTERM` runs a short sequence:

1. New rooms are refused with `server_restarting`.
2. `/readyz` turns to 503.
3. The server waits up to `OANQUAN_DRAIN_TIMEOUT` for running games to finish. A
   room in its lobby does not count. Bot and same-device games have no clock, so
   the timeout can pass with those still running.
4. Everyone still connected is told the server is restarting. Two seconds later the
   process closes its listeners and exits.

A second signal during a drain ends the process at once.

The container runtime bounds all of this, because it follows its stop grace period
with `SIGKILL`, which gives players no notice. Keep

    OANQUAN_DRAIN_TIMEOUT + 2s  <  container stop grace

so at Docker's default grace of 10 seconds, the timeout stays at or below about
`6s`. To let online games ride out a turn or more, raise the stop grace first.

## What a restart costs

Game state does not survive a restart, by decision. A game that does not finish
inside the drain window is lost, and an open tab reconnects, is told its session
cannot resume, and returns to the start screen.
