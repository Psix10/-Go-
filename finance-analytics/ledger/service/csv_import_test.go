package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestParseTransactionsCSV(t *testing.T) {
	const header = "amount,category,description,date\n"

	cases := []struct {
		name       string
		input      string
		wantTotal  int
		wantValid  int
		wantErrors int
		wantFatal  bool
	}{
		{
			name:      "valid",
			input:     header + "300,food,lunch,2026-11-23\n",
			wantTotal: 1,
			wantValid: 1,
		},
		{
			name: "export format",
			input: "id,amount,category,description,date\n" +
				"99,300,food,lunch,2026-11-23\n",
			wantTotal: 1,
			wantValid: 1,
		},
		{
			name:      "UTF8 BOM",
			input:     "\uFEFF" + header + "300,food,lunch,2026-11-23\n",
			wantTotal: 1,
			wantValid: 1,
		},
		{
			name: "quoted description",
			input: header +
				"300,food,\"lunch, coffee\",2026-11-23\n",
			wantTotal: 1,
			wantValid: 1,
		},
		{
			name: "mixed valid and invalid",
			input: header +
				"300,food,lunch,2026-11-23\n" +
				"-1,food,invalid,2026-11-23\n",
			wantTotal:  2,
			wantValid:  1,
			wantErrors: 1,
		},
		{
			name:       "not a number",
			input:      header + "oops,food,lunch,2026-11-23\n",
			wantTotal:  1,
			wantErrors: 1,
		},
		{
			name:       "NaN",
			input:      header + "NaN,food,lunch,2026-11-23\n",
			wantTotal:  1,
			wantErrors: 1,
		},
		{
			name:       "infinity",
			input:      header + "+Inf,food,lunch,2026-11-23\n",
			wantTotal:  1,
			wantErrors: 1,
		},
		{
			name:       "empty category",
			input:      header + "300, ,lunch,2026-11-23\n",
			wantTotal:  1,
			wantErrors: 1,
		},
		{
			name:       "invalid date",
			input:      header + "300,food,lunch,2026-02-30\n",
			wantTotal:  1,
			wantErrors: 1,
		},
		{"empty file", "", 0, 0, 0, true},
		{"header only", header, 0, 0, 0, true},
		{"wrong header", "sum,category\n300,food\n", 0, 0, 0, true},
		{"wrong field count", header + "300,food\n", 0, 0, 0, true},
		{"broken quotes", header + "300,food,\"broken,date\n", 0, 0, 0, true},
		{
			name: "too many records",
			input: header + strings.Repeat(
				"1,food,lunch,2026-11-23\n",
				MaxCSVImportRows+1,
			),
			wantFatal: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseTransactionsCSV(
				context.Background(),
				strings.NewReader(tc.input),
			)

			if tc.wantFatal {
				if err == nil {
					t.Fatal("expected file-level error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got.Total != tc.wantTotal ||
				len(got.Rows) != tc.wantValid ||
				len(got.Errors) != tc.wantErrors {
				t.Fatalf("unexpected result: %+v", got)
			}

			for _, row := range got.Rows {
				if row.Transaction.ID != 0 {
					t.Fatal("import must not reuse exported IDs")
				}
			}
		})
	}
}

func TestParseTransactionsCSVRecordNumbers(t *testing.T) {
	input := "amount,category,description,date\n" +
		"10,food,lunch,2026-11-23\n" +
		"0,food,invalid,2026-11-23\n"

	got, err := ParseTransactionsCSV(
		context.Background(),
		strings.NewReader(input),
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Rows) != 1 || got.Rows[0].Row != 2 {
		t.Fatalf("unexpected valid records: %+v", got.Rows)
	}

	if len(got.Errors) != 1 || got.Errors[0].Row != 3 {
		t.Fatalf("unexpected errors: %+v", got.Errors)
	}
}

func TestParseTransactionsCSVCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := ParseTransactionsCSV(ctx, strings.NewReader(""))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
