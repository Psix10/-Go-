# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27.1
FROM golang:${GO_VERSION}-alpine AS build

ARG GOOSE_VERSION=v3.24.1

ENV CGO_ENABLED=0
ENV GOBIN=/out

RUN go install \
    github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}

FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=build /out/goose /usr/local/bin/goose

COPY ledger/migrations/ /migrations/ledger/
COPY gateway/migrations/ /migrations/auth/

USER 10001:10001

ENTRYPOINT ["/usr/local/bin/goose"]