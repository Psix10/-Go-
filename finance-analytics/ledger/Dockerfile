# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27.1
FROM golang:${GO_VERSION}-alpine AS build

ENV GOWORK=off
ENV CGO_ENABLED=0

WORKDIR /src/ledger

COPY ledger/go.mod ledger/go.sum ./
RUN go mod download

COPY ledger/ ./

RUN go build -mod=readonly -trimpath \
    -ldflags="-s -w" \
    -o /out/ledger ./cmd/ledger

FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=build /out/ledger /app/ledger

USER 10001:10001

EXPOSE 50051

ENTRYPOINT ["/app/ledger"]