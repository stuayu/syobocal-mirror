FROM docker.io/library/node:24-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web ./
RUN npm run build

FROM docker.io/library/golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/web.go ./web/
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /goyomi ./cmd/goyomi

# podman-compose は healthcheck をシェル経由で実行するので、シェルのあるイメージを使う。
FROM docker.io/library/alpine:3
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 65532 app
WORKDIR /app
COPY --from=build /goyomi /app/goyomi
COPY config/channel_map.json config/channel_logos.json ./config/
COPY third_party ./third_party
USER app
EXPOSE 3000
ENTRYPOINT ["/app/goyomi"]
CMD ["serve"]
