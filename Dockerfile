# One image: the binary and the built frontend. Rooms live in memory, so there
# is no data to copy in and no volume to mount.
#
# Both build stages run on the build machine's own platform: the frontend is
# static files and Go cross-compiles, so an ARM64 image needs no emulated Node
# or Go. The final stage has no RUN step, so it needs no emulation either.

# --- the frontend -----------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:24-alpine AS web

WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- the binary -------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1-alpine AS build

# What GET /version answers and the startup log line carries. .dockerignore
# deliberately keeps .git out of the build context, so a stale copy never ships
# and git describe cannot run in here; a caller that wants a real version passes
# it in, the way `make image` does. Unset, this defaults to "dev", which is
# honest about an unstamped build.
ARG VERSION=dev
ARG TARGETARCH

WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
# CGO_ENABLED=0 is what makes a distroless static image possible.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/oanquan-server ./cmd/oanquan-server

# --- the image --------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/oanquan-server /app/oanquan-server
COPY --from=web /src/web/build /app/web
COPY NOTICE /app/NOTICE
COPY LICENSE /app/LICENSE

ENV OANQUAN_ADDR=:8080 \
    OANQUAN_WEB_DIR=/app/web

EXPOSE 8080
USER nonroot:nonroot

# The image has no curl or wget, so the health check is the binary itself:
# -healthcheck GETs /healthz on OANQUAN_ADDR and exits 0 or 1. It is liveness
# only; /readyz is the drain signal a load balancer polls.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/oanquan-server", "-healthcheck"]
ENTRYPOINT ["/app/oanquan-server"]
