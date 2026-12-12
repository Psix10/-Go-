package service

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const MaxCSVImportRows = 1000

type CSVRowError struct {
	Row   int    `json:"row"`
	Error string `json:"error"`
}

type CSVImportRow struct {
	Row         int
	Transaction Transaction
}

type CSVImportData struct {
	Total  int
	Rows   []CSVImportRow
	Errors []CSVRowError
}

// ParseTransactionsCSV validates a complete CSV without writing to storage.
// Row numbers refer to CSV records: the header is record 1.
func ParseTransactionsCSV(
	ctx context.Context,
	input io.Reader,
) (CSVImportData, error) {
	result := CSVImportData{
		Rows:   make([]CSVImportRow, 0),
		Errors: make([]CSVRowError, 0),
	}

	if err := ctx.Err(); err != nil {
		return CSVImportData{}, err
	}

	reader := csv.NewReader(input)

	header, err := reader.Read()
	if err == io.EOF {
		return CSVImportData{}, fmt.Errorf("CSV file is empty")
	}
	if err != nil {
		return CSVImportData{}, fmt.Errorf("read CSV header: %w", err)
	}

	header[0] = strings.TrimPrefix(header[0], "\uFEFF")

	offset := 0

	switch strings.Join(header, ",") {
	case "amount,category,description,date":
	case "id,amount,category,description,date":
		offset = 1
	default:
		return CSVImportData{}, fmt.Errorf(
			"expected CSV header amount,category,description,date " +
				"or id,amount,category,description,date",
		)
	}

	for row := 2; ; row++ {
		if err := ctx.Err(); err != nil {
			return CSVImportData{}, err
		}

		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return CSVImportData{}, fmt.Errorf(
				"read CSV record %d: %w", row, err,
			)
		}

		result.Total++
		if result.Total > MaxCSVImportRows {
			return CSVImportData{}, fmt.Errorf(
				"CSV must contain at most %d data records",
				MaxCSVImportRows,
			)
		}

		tx, err := parseCSVTransaction(record[offset:])
		if err != nil {
			result.Errors = append(result.Errors, CSVRowError{
				Row:   row,
				Error: err.Error(),
			})
			continue
		}

		result.Rows = append(result.Rows, CSVImportRow{
			Row:         row,
			Transaction: tx,
		})
	}

	if err := ctx.Err(); err != nil {
		return CSVImportData{}, err
	}

	if result.Total == 0 {
		return CSVImportData{}, fmt.Errorf("CSV contains no data records")
	}

	return result, nil
}

func parseCSVTransaction(record []string) (Transaction, error) {
	amount, err := strconv.ParseFloat(strings.TrimSpace(record[0]), 64)
	if err != nil {
		return Transaction{}, fmt.Errorf("amount must be a number")
	}

	date, err := time.Parse("2006-01-02", strings.TrimSpace(record[3]))
	if err != nil {
		return Transaction{}, fmt.Errorf("date must have format YYYY-MM-DD")
	}

	tx := Transaction{
		Amount:      amount,
		Category:    record[1],
		Description: record[2],
		Date:        date,
	}

	if err := tx.Validate(); err != nil {
		return Transaction{}, err
	}

	return tx, nil
}
