FROM golang:1.24-alpine AS build

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/image-host ./cmd/server

FROM alpine:3.21

RUN addgroup -S app && adduser -S app -G app
WORKDIR /app
COPY --from=build /out/image-host /app/image-host
COPY migrations /app/migrations
COPY seeds /app/seeds
COPY config /app/config-defaults
RUN mkdir -p /app/data /app/uploads /app/logs /app/config && chown -R app:app /app
USER app

ENV APP_HTTP_ADDR=:8080
ENV APP_DB_PATH=/app/data/app.db
ENV APP_UPLOAD_PATH=/app/uploads
ENV APP_LOG_PATH=/app/logs
ENV APP_CONFIG_PATH=/app/config
ENV APP_MIGRATIONS_PATH=/app/migrations
ENV APP_BLOCK_RULES_SEED_PATH=/app/seeds/default_block_rules.sql
ENV APP_BLOCK_RULES_CONFIG_PATH=/app/config-defaults/default_block_rules.yaml
ENV APP_MAX_UPLOAD_BYTES=20971520
ENV APP_MAX_BATCH_FILES=100

EXPOSE 8080
CMD ["/app/image-host"]
