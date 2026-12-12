package api

import (
	"context"
	"log"
	"net/http"
)

type csvExporter interface {
	ExportTransactionsCSV(context.Context) ([]byte, error)
}

func (h *Handler) ExportTransactionsCSV(
	w http.ResponseWriter,
	r *http.Request,
) {
	exporter, ok := h.service.(csvExporter)
	if !ok {
		log.Print("CSV export service is not configured")
		writeError(
			w,
			http.StatusInternalServerError,
			"internal server error",
		)
		return
	}

	content, err := exporter.ExportTransactionsCSV(r.Context())
	if err != nil {
		writeServiceError(w, "ExportTransactionsCSV", err)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set(
		"Content-Disposition",
		`attachment; filename="transactions.csv"`,
	)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	if _, err := w.Write(content); err != nil {
		log.Printf("ExportTransactionsCSV response write failed: %v", err)
	}
}
