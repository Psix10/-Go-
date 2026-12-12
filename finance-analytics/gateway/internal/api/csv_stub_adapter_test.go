package api

import (
	"bytes"
	"context"
	"errors"

	"ledger/service"
)

func (s *csvImportStub) ImportTransactionsCSV(
	ctx context.Context,
	content []byte,
) (service.CSVImportResult, error) {
	data, err := service.ParseTransactionsCSV(
		ctx,
		bytes.NewReader(content),
	)
	if err != nil {
		if errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded) {
			return service.CSVImportResult{}, err
		}

		return service.CSVImportResult{}, &service.ValidationError{
			Err: err,
		}
	}

	return service.ExecuteCSVImport(ctx, s, data)
}
