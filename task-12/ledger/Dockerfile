FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/ledger ./cmd/ledger

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/healthcheck ./cmd/healthcheck

RUN CGO_ENABLED=0 GOBIN=/out \
    go install github.com/pressly/goose/v3/cmd/goose@latest

FROM alpine:3.23

RUN apk add --no-cache ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /out/ledger /app/ledger
COPY --from=builder /out/healthcheck /app/healthcheck
COPY --from=builder /out/goose /usr/local/bin/goose

COPY migrations/ /app/migrations/
COPY docker-entrypoint.sh /app/docker-entrypoint.sh

RUN chmod +x /app/docker-entrypoint.sh

USER app

EXPOSE 50051

CMD ["/app/docker-entrypoint.sh"]
