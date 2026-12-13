# Proxy for build stage (go mod download) passed via standard build-args
# HTTP_PROXY / HTTPS_PROXY — set by docker-compose.yml from PROXY_URL.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
# timetzdata — timezone database embedded in binary, apk not needed in final image
RUN CGO_ENABLED=0 go build -trimpath -tags timetzdata -ldflags="-s -w" -o /engbot ./cmd/engbot

FROM alpine:3.20
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
RUN adduser -D -u 10001 bot && mkdir -p /app/data && chown bot /app/data
COPY --from=build /engbot /app/engbot
COPY docker-entrypoint.sh /app/docker-entrypoint.sh
USER bot
WORKDIR /app
VOLUME /app/data
ENV DB_PATH=/app/data/engbot.db
ENTRYPOINT ["/app/docker-entrypoint.sh"]