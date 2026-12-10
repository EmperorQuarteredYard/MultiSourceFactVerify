FROM golang:1.26-alpine AS build
# 默认走 goproxy.cn（国内可达）；CI / 海外构建可用 --build-arg GOPROXY=https://proxy.golang.org,direct 覆盖。
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/msfv-server ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/msfv-smoke ./cmd/smoke

FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
WORKDIR /app
COPY --from=build /out/msfv-server /usr/local/bin/msfv-server
COPY --from=build /out/msfv-smoke /usr/local/bin/msfv-smoke
COPY --from=build /src/migrations /app/migrations
COPY --from=build /src/prompts /app/prompts
EXPOSE 18080
ENTRYPOINT ["/usr/local/bin/msfv-server"]
CMD ["server"]
