package domain

const (
	DefaultBulkWorkers = 4
	MaxBulkWorkers     = 32
)

type BulkTransactionInput struct {
	Amount      float64
	Category    string
	Description string
	Date        string
}

type BulkImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type BulkImportSummary struct {
	Accepted int               `json:"accepted"`
	Rejected int               `json:"rejected"`
	Errors   []BulkImportError `json:"errors"`
}
