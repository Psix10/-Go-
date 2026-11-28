FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./...

FROM alpine:latest
WORKDIR /app
COPY --from=builder /src/migrations /app/migrations
