#!/bin/sh
set -eu

echo "========== LEDGER COVERAGE =========="
cd /src/ledger

go test \
  -tags=integration \
  -count=1 \
  -p=1 \
  -parallel=1 \
  -timeout=300s \
  -covermode=atomic \
  -coverprofile=/coverage/ledger/cover.out \
  ./...

test -s /coverage/ledger/cover.out

go tool cover -func=/coverage/ledger/cover.out \
  > /coverage/ledger/summary.txt

echo "========== LEDGER TOTAL =========="
tail -n 1 /coverage/ledger/summary.txt

echo "========== GATEWAY COVERAGE =========="
cd /src/gateway

go test \
  -tags=integration \
  -count=1 \
  -p=1 \
  -parallel=1 \
  -timeout=300s \
  -covermode=atomic \
  -coverprofile=/coverage/gateway/cover.out \
  ./...

test -s /coverage/gateway/cover.out

go tool cover -func=/coverage/gateway/cover.out \
  > /coverage/gateway/summary.txt

echo "========== GATEWAY TOTAL =========="
tail -n 1 /coverage/gateway/summary.txt

echo "========== COVERAGE COMPLETE =========="
