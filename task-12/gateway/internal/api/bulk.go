package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"ledger/service"
)

func (h *Handler) BulkTransactions(
	w http.ResponseWriter,
	r *http.Request,
) {
	workers := service.DefaultBulkWorkers

	if values, exists := r.URL.Query()["workers"]; exists {
		if len(values) != 1 {
			writeError(w, http.StatusBadRequest, "workers must be specified once")
			return
		}

		parsed, err := strconv.Atoi(values[0])
		if err != nil || parsed < 1 || parsed > service.MaxBulkWorkers {
			writeError(
				w,
				http.StatusBadRequest,
				"workers must be an integer between 1 and "+
					strconv.Itoa(service.MaxBulkWorkers),
			)
			return
		}

		workers = parsed
	}

	var requests []CreateTransactionRequest

	decoder := json.NewDecoder(r.Body)

	if err := decoder.Decode(&requests); err != nil {
		writeError(w, http.StatusBadRequest, "expected a JSON array of transactions")
		return
	}

	if requests == nil {
		writeError(w, http.StatusBadRequest, "expected a JSON array, not null")
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, http.StatusBadRequest, "body must contain a single JSON array")
		return
	}

	items := make([]service.BulkTransactionInput, len(requests))

	for i, request := range requests {
		items[i] = service.BulkTransactionInput{
			Amount:      request.Amount,
			Category:    request.Category,
			Description: request.Description,
			Date:        request.Date,
		}
	}

	summary, err := h.service.ImportTransactions(
		r.Context(),
		items,
		workers,
	)

	if err != nil {
		if errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded) {
			log.Printf("ImportTransactions canceled: %v", err)

			writeJSON(w, http.StatusGatewayTimeout, struct {
				Error   string                    `json:"error"`
				Summary service.BulkImportSummary `json:"summary"`
			}{
				Error:   "request canceled or timed out",
				Summary: summary,
			})
			return
		}

		writeServiceError(w, "ImportTransactions", err)
		return
	}

	writeJSON(w, http.StatusOK, summary)
}
