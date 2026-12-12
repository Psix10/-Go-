package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

type TransactionAdder interface {
	AddTransaction(context.Context, Transaction) (Transaction, error)
}

type CSVImportResult struct {
	Total       int           `json:"total"`
	Created     int           `json:"created"`
	Rejected    int           `json:"rejected"`
	Unprocessed int           `json:"unprocessed"`
	Errors      []CSVRowError `json:"errors"`
}

// ExecuteCSVImport processes data returned by ParseTransactionsCSV.
// Successful writes are not rolled back if a later write fails.
func ExecuteCSVImport(
	ctx context.Context,
	adder TransactionAdder,
	data CSVImportData,
) (CSVImportResult, error) {
	result := CSVImportResult{
		Total:       data.Total,
		Rejected:    len(data.Errors),
		Unprocessed: len(data.Rows),
		Errors:      append([]CSVRowError{}, data.Errors...),
	}

	defer func() {
		sort.Slice(result.Errors, func(i, j int) bool {
			return result.Errors[i].Row < result.Errors[j].Row
		})
	}()

	for _, row := range data.Rows {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		_, err := adder.AddTransaction(ctx, row.Transaction)

		if err == nil {
			result.Created++
			result.Unprocessed--
			continue
		}

		var validationErr *ValidationError

		switch {
		case errors.Is(err, context.Canceled),
			errors.Is(err, context.DeadlineExceeded):
			return result, err

		case errors.Is(err, ErrBudgetExceeded),
			errors.As(err, &validationErr):
			result.Rejected++
			result.Unprocessed--
			result.Errors = append(result.Errors, CSVRowError{
				Row:   row.Row,
				Error: err.Error(),
			})

		default:
			return result, fmt.Errorf(
				"import CSV record %d: %w",
				row.Row,
				err,
			)
		}
	}

	return result, nil
}
