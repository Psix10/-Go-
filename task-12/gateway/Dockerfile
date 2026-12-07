FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY ledger/go.mod ledger/go.sum ./ledger/
COPY gateway/go.mod gateway/go.sum ./gateway/

WORKDIR /src/gateway
RUN go mod download

COPY ledger/ /src/ledger/
COPY gateway/ /src/gateway/

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/gateway .

FROM alpine:3.23

RUN apk add --no-cache ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /out/gateway /app/gateway

USER app

EXPOSE 8080

CMD ["/app/gateway"]
