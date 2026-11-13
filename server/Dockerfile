# MultiSourceFactVerify server — one image, three entry points.
#
#   api        :18080
#   worker
#   migrate    one-shot, run by the compose "migrate" service
#
# The image carries no secrets. Everything is read from the environment at
# start (12-factor); server/.env stays on the host and is never copied in.
FROM golang:1.26-alpine AS build

WORKDIR /src

# The module proxy is an ARG so a build does not depend on the host's DNS.
# On this dev machine proxy.golang.org resolves to 127.0.0.1 (a hosts-file
# override), which makes the default proxy unusable inside the container.
# Override with: docker compose build --build-arg GOPROXY=https://proxy.golang.org,direct
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}

# Module download is its own layer so code edits do not re-fetch dependencies.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binaries: the runtime image needs no libc and no Go toolchain.
# CGO is off because the pgx driver is pure Go.
ENV CGO_ENABLED=0 GOOS=linux
RUN go build -trimpath -ldflags="-s -w" -o /out/api        ./cmd/api \
 && go build -trimpath -ldflags="-s -w" -o /out/worker     ./cmd/worker \
 && go build -trimpath -ldflags="-s -w" -o /out/contractgen ./cmd/contractgen \
 && go build -trimpath -ldflags="-s -w" -o /out/replay     ./cmd/replay

FROM alpine:3.20

# ca-certificates: TLS to OpenCode / DeepSeek. tzdata: the replay price tier is
# computed in Beijing time.
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 msfv

WORKDIR /app
COPY --from=build /out/ /app/

USER msfv

EXPOSE 18080

# Default entry point is the API; compose overrides it for worker and migrate.
ENTRYPOINT ["/app/api"]

# The image has no shell script deciding what to run: the entry point is the
# binary, so `docker run <image> migrate` and `... promote-admin <email>` work
# exactly like they do on the host.
