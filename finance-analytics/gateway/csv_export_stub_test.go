package main

import (
	"context"

	"ledger/service"
)

func (s *exportServiceStub) ExportTransactionsCSV(
	ctx context.Context,
) ([]byte, error) {
	return service.ExportTransactionsCSV(ctx, s)
}
