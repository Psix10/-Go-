# syntax=docker/dockerfile:1

FROM finance-analytics-migrations:dev AS migration-tools

FROM golang:1.27.1-alpine

RUN apk add --no-cache build-base ca-certificates

ENV CGO_ENABLED=1
ENV GOWORK=off

COPY --from=migration-tools /usr/local/bin/goose /usr/local/bin/goose

WORKDIR /src

COPY ledger/ /src/ledger/
COPY gateway/ /src/gateway/

WORKDIR /src/ledger
RUN go mod download

WORKDIR /src/gateway
RUN go mod download

WORKDIR /src
