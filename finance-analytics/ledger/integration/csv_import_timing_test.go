//go:build integration

package integration

import (
"context"
"fmt"
"strings"
"testing"
"time"

"ledger/service"
)

func TestCSVImportThousandRowsTiming(t *testing.T) {
svc := newTestService(t)

ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
defer cancel()

var input strings.Builder
input.WriteString("amount,category,description,date\n")

for i := 1; i <= service.MaxCSVImportRows; i++ {
fmt.Fprintf(&input, "10,csv-bulk-timing,row %d,2024-01-15\n", i)
}

data, err := service.ParseTransactionsCSV(ctx, strings.NewReader(input.String()))
if err != nil {
t.Fatalf("parse CSV: %v", err)
}

started := time.Now()
result, err := service.ExecuteCSVImport(ctx, svc, data)
elapsed := time.Since(started)

if err != nil {
t.Fatalf("execute CSV import: %v; result=%+v", err, result)
}

t.Logf("imported %d rows in %v (%v per row)",
result.Created, elapsed, elapsed/time.Duration(result.Created))

if result.Total != 1000 || result.Created != 1000 ||
result.Rejected != 0 || result.Unprocessed != 0 {
t.Fatalf("unexpected result: %+v", result)
}

if got := len(mustListTransactions(t, svc)); got != 1000 {
t.Fatalf("stored transactions=%d, want 1000", got)
}
}