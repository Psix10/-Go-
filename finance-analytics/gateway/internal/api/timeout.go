package api

import (
	"context"
	"net/http"
	"time"
)

const DefaultRequestTimeout = 2 * time.Second

const CSVImportTimeout = 15 * time.Second

func RequestTimeout(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		if ctx.Err() != nil {
			writeError(w, http.StatusGatewayTimeout, "request canceled or timed out")
			return
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
