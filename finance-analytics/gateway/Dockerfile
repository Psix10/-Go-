# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27.1
FROM golang:${GO_VERSION}-alpine AS build

ENV GOWORK=off
ENV CGO_ENABLED=0

WORKDIR /src

COPY ledger/go.mod ledger/go.sum ./ledger/
COPY gateway/go.mod gateway/go.sum ./gateway/

WORKDIR /src/gateway
RUN go mod download

COPY ledger/ /src/ledger/
COPY gateway/ /src/gateway/

RUN go build -mod=readonly -trimpath \
    -ldflags="-s -w" \
    -o /out/gateway .

FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=build /out/gateway /app/gateway

USER 10001:10001

EXPOSE 8080

ENTRYPOINT ["/app/gateway"]