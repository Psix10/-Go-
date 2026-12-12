package api

import (
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"

	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxCSVImportBytes int64 = 2 * 1024 * 1024

type csvImporter interface {
	ImportTransactionsCSV(
		context.Context,
		[]byte,
	) (service.CSVImportResult, error)
}

type csvImportFailure struct {
	Error string `json:"error"`
	service.CSVImportResult
}

func (h *Handler) ImportTransactionsCSV(
	w http.ResponseWriter,
	r *http.Request,
) {
	mediaType, params, err := mime.ParseMediaType(
		r.Header.Get("Content-Type"),
	)
	if err != nil || mediaType != "text/csv" {
		writeError(
			w,
			http.StatusUnsupportedMediaType,
			"Content-Type must be text/csv",
		)
		return
	}

	if charset := params["charset"]; charset != "" &&
		!strings.EqualFold(charset, "utf-8") {
		writeError(
			w,
			http.StatusUnsupportedMediaType,
			"CSV charset must be utf-8",
		)
		return
	}

	if r.ContentLength > maxCSVImportBytes {
		writeError(
			w,
			http.StatusRequestEntityTooLarge,
			"CSV body exceeds 2 MiB",
		)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxCSVImportBytes)
	defer r.Body.Close()

	content, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError

		switch {
		case errors.As(err, &maxErr):
			writeError(
				w,
				http.StatusRequestEntityTooLarge,
				"CSV body exceeds 2 MiB",
			)

		case errors.Is(err, context.Canceled),
			errors.Is(err, context.DeadlineExceeded):
			writeServiceError(w, "ReadCSVBody", err)

		default:
			writeError(w, http.StatusBadRequest, "cannot read CSV body")
		}
		return
	}

	importer, ok := h.service.(csvImporter)
	if !ok {
		log.Print("CSV import service is not configured")
		writeError(
			w,
			http.StatusInternalServerError,
			"internal server error",
		)
		return
	}

	result, err := importer.ImportTransactionsCSV(r.Context(), content)
	if err == nil {
		writeJSON(w, http.StatusOK, result)
		return
	}

	if status.Code(err) == codes.ResourceExhausted {
		writeError(
			w,
			http.StatusRequestEntityTooLarge,
			"CSV body exceeds 2 MiB",
		)
		return
	}

	var validationErr *service.ValidationError
	if errors.As(err, &validationErr) {
		writeServiceError(w, "ImportTransactionsCSV", err)
		return
	}

	canceled := errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)

	httpStatus := http.StatusInternalServerError
	message := "import interrupted; some transactions may already have been created"

	if canceled {
		httpStatus = http.StatusGatewayTimeout
		message = "import canceled or timed out; some transactions may already have been created"
	}

	log.Printf("ImportTransactionsCSV: %v", err)

	if result.Total == 0 {
		// No partial result was received. Do not invent zero counters:
		// writes may already have happened on the remote server.
		writeError(w, httpStatus, message)
		return
	}

	writeJSON(w, httpStatus, csvImportFailure{
		Error:           message,
		CSVImportResult: result,
	})
}
