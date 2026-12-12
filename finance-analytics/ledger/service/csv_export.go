package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
)

type TransactionLister interface {
	ListTransactions(context.Context) ([]Transaction, error)
}

func ExportTransactionsCSV(
	ctx context.Context,
	lister TransactionLister,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	transactions, err := lister.ListTransactions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list transactions for CSV: %w", err)
	}

	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)

	if err := writer.Write([]string{
		"id",
		"amount",
		"category",
		"description",
		"date",
	}); err != nil {
		return nil, fmt.Errorf("write CSV header: %w", err)
	}

	for _, tx := range transactions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		record := []string{
			strconv.Itoa(tx.ID),
			strconv.FormatFloat(tx.Amount, 'f', 2, 64),
			csvExportTextCell(tx.Category),
			csvExportTextCell(tx.Description),
			tx.Date.Format("2006-01-02"),
		}

		if err := writer.Write(record); err != nil {
			return nil, fmt.Errorf("write CSV record: %w", err)
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("flush CSV: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

func csvExportTextCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")

	if strings.HasPrefix(value, "\t") ||
		strings.HasPrefix(value, "\r") ||
		strings.HasPrefix(value, "\n") ||
		strings.HasPrefix(trimmed, "=") ||
		strings.HasPrefix(trimmed, "+") ||
		strings.HasPrefix(trimmed, "-") ||
		strings.HasPrefix(trimmed, "@") {
		return "'" + value
	}

	return value
}
