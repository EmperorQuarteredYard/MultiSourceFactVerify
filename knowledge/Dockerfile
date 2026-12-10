FROM golang:1.26-alpine AS build
# 默认走 goproxy.cn（国内可达）；CI / 海外构建可用 --build-arg GOPROXY=https://proxy.golang.org,direct 覆盖。
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/knowledge ./cmd/knowledge

FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
COPY --from=build /out/knowledge /usr/local/bin/knowledge
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/knowledge"]
