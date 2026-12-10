FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/msfv-server ./cmd/server

FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
WORKDIR /app
COPY --from=build /out/msfv-server /usr/local/bin/msfv-server
COPY --from=build /src/migrations /app/migrations
COPY --from=build /src/prompts /app/prompts
EXPOSE 18080
ENTRYPOINT ["/usr/local/bin/msfv-server"]
CMD ["server"]
