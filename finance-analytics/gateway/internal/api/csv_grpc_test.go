package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	pb "ledger/gen/ledger/v1"
	"ledger/service"
	"ledger/transport/grpcledger"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type csvGRPCService struct {
	service.Service

	mu           sync.Mutex
	transactions []service.Transaction
	addCalls     int
}

func (s *csvGRPCService) AddTransaction(
	ctx context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return service.Transaction{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.addCalls++

	if tx.Amount == 800 {
		return service.Transaction{}, service.ErrBudgetExceeded
	}

	tx.ID = len(s.transactions) + 1
	s.transactions = append(s.transactions, tx)

	return tx, nil
}

func (s *csvGRPCService) ListTransactions(
	ctx context.Context,
) ([]service.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]service.Transaction{}, s.transactions...), nil
}

func (s *csvGRPCService) snapshot() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.addCalls, len(s.transactions)
}

func TestCSVHTTPThroughGRPC(t *testing.T) {
	t.Parallel()

	business := &csvGRPCService{}

	var callsMu sync.Mutex
	rpcCalls := make(map[string]int)

	rpcCount := func(method string) int {
		callsMu.Lock()
		defer callsMu.Unlock()

		return rpcCalls[method]
	}

	listener := bufconn.Listen(1024 * 1024)

	server := grpc.NewServer(
		grpc.UnaryInterceptor(
			func(
				ctx context.Context,
				req any,
				info *grpc.UnaryServerInfo,
				handler grpc.UnaryHandler,
			) (any, error) {
				callsMu.Lock()
				rpcCalls[info.FullMethod]++
				callsMu.Unlock()

				return handler(ctx, req)
			},
		),
	)

	pb.RegisterLedgerServiceServer(
		server,
		grpcledger.NewServer(business),
	)

	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
		<-serverDone
	})

	conn, err := grpc.NewClient(
		"passthrough:///csv-http-test",
		grpc.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			},
		),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create gRPC client: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
	})

	client := grpcledger.NewClient(
		pb.NewLedgerServiceClient(conn),
	)

	handler := New(client).Routes()

	request := func(
		method, path, contentType, body string,
	) *httptest.ResponseRecorder {
		t.Helper()

		req := httptest.NewRequest(
			method,
			path,
			strings.NewReader(body),
		)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec
	}

	const importMethod = "/ledger.v1.LedgerService/ImportTransactionsCSV"
	const exportMethod = "/ledger.v1.LedgerService/ExportTransactionsCSV"
	const addMethod = "/ledger.v1.LedgerService/AddTransaction"
	const listMethod = "/ledger.v1.LedgerService/ListTransactions"

	// Only the first row is stored:
	// the second fails validation, the third exceeds the test budget.
	importResponse := request(
		http.MethodPost,
		"/api/transactions/import.csv",
		"text/csv; charset=utf-8",
		"amount,category,description,date\n"+
			"100,food,lunch,2026-12-06\n"+
			"-1,food,invalid,2026-12-06\n"+
			"800,food,budget,2026-12-06\n",
	)

	if importResponse.Code != http.StatusOK {
		t.Fatalf(
			"import status=%d; body=%s",
			importResponse.Code,
			importResponse.Body.String(),
		)
	}

	var result service.CSVImportResult
	if err := json.Unmarshal(importResponse.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode import result: %v", err)
	}

	if result.Total != 3 ||
		result.Created != 1 ||
		result.Rejected != 2 ||
		result.Unprocessed != 0 ||
		len(result.Errors) != 2 {
		t.Fatalf("unexpected import result: %+v", result)
	}

	if result.Errors[0].Row != 3 || result.Errors[1].Row != 4 {
		t.Fatalf("CSV row numbers lost: %+v", result.Errors)
	}

	if got := rpcCount(importMethod); got != 1 {
		t.Fatalf("import RPC count=%d, want 1", got)
	}
	if got := rpcCount(addMethod); got != 0 {
		t.Fatalf("Gateway issued %d per-row AddTransaction RPCs", got)
	}

	addCalls, stored := business.snapshot()
	if addCalls != 2 || stored != 1 {
		t.Fatalf("business calls=%d, stored=%d", addCalls, stored)
	}

	exportResponse := request(
		http.MethodGet,
		"/api/transactions/export.csv",
		"",
		"",
	)

	if exportResponse.Code != http.StatusOK {
		t.Fatalf(
			"export status=%d; body=%s",
			exportResponse.Code,
			exportResponse.Body.String(),
		)
	}

	if got := exportResponse.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Fatalf("unexpected Content-Type: %q", got)
	}
	if got := exportResponse.Header().Get("Content-Disposition"); got != `attachment; filename="transactions.csv"` {
		t.Fatalf("unexpected Content-Disposition: %q", got)
	}

	records, err := csv.NewReader(
		bytes.NewReader(exportResponse.Body.Bytes()),
	).ReadAll()
	if err != nil {
		t.Fatalf("parse exported CSV: %v", err)
	}

	if len(records) != 2 {
		t.Fatalf("expected header and one row: %#v", records)
	}

	wantHeader := "id,amount,category,description,date"
	if got := strings.Join(records[0], ","); got != wantHeader {
		t.Fatalf("unexpected CSV header: %q", got)
	}

	wantRow := "1,100.00,food,lunch,2026-12-06"
	if got := strings.Join(records[1], ","); got != wantRow {
		t.Fatalf("unexpected CSV row: %q", got)
	}

	if got := rpcCount(exportMethod); got != 1 {
		t.Fatalf("export RPC count=%d, want 1", got)
	}
	if got := rpcCount(listMethod); got != 0 {
		t.Fatalf("Gateway issued %d ListTransactions RPCs for export", got)
	}

	// A structurally invalid file must not cause any writes,
	// including the valid row before the broken record.
	badResponse := request(
		http.MethodPost,
		"/api/transactions/import.csv",
		"text/csv",
		"amount,category,description,date\n"+
			"200,food,valid,2026-12-06\n"+
			"300,food\n",
	)

	if badResponse.Code != http.StatusBadRequest {
		t.Fatalf(
			"malformed import status=%d; body=%s",
			badResponse.Code,
			badResponse.Body.String(),
		)
	}

	addCalls, stored = business.snapshot()
	if addCalls != 2 || stored != 1 {
		t.Fatalf(
			"malformed file caused writes: calls=%d, stored=%d",
			addCalls,
			stored,
		)
	}

	if got := rpcCount(importMethod); got != 2 {
		t.Fatalf("total import RPC count=%d, want 2", got)
	}

	// HTTP validation must reject this request before any RPC.
	wrongTypeResponse := request(
		http.MethodPost,
		"/api/transactions/import.csv",
		"application/json",
		"{}",
	)

	if wrongTypeResponse.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("wrong content type status=%d", wrongTypeResponse.Code)
	}
	if got := rpcCount(importMethod); got != 2 {
		t.Fatalf("invalid Content-Type reached Ledger: RPC count=%d", got)
	}
}
