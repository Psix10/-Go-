package grpcserver

import (
	"context"
	"errors"
	"log"
	"time"

	pb "ledger/ledger/v1"
	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const dateLayout = "2006-01-02"

type Server struct {
	pb.UnimplementedLedgerServiceServer
	service service.Service
}

var _ pb.LedgerServiceServer = (*Server)(nil)

func New(svc service.Service) *Server {
	return &Server{service: svc}
}

func (s *Server) AddTransaction(
	ctx context.Context,
	req *pb.CreateTransactionRequest,
) (*pb.Transaction, error) {
	date, err := parseDate(req.GetDate(), "date")
	if err != nil {
		return nil, err
	}

	created, err := s.service.AddTransaction(ctx, service.Transaction{
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        date,
	})
	if err != nil {
		return nil, serviceError("AddTransaction", err)
	}

	return transactionToProto(created), nil
}

func (s *Server) ListTransactions(
	ctx context.Context,
	_ *emptypb.Empty,
) (*pb.ListTransactionsResponse, error) {
	items, err := s.service.ListTransactions(ctx)
	if err != nil {
		return nil, serviceError("ListTransactions", err)
	}

	response := &pb.ListTransactionsResponse{
		Transactions: make([]*pb.Transaction, 0, len(items)),
	}

	for _, item := range items {
		response.Transactions = append(
			response.Transactions,
			transactionToProto(item),
		)
	}

	return response, nil
}

func (s *Server) SetBudget(
	ctx context.Context,
	req *pb.CreateBudgetRequest,
) (*pb.Budget, error) {
	period := req.GetPeriod()
	if period == "" {
		period = "month"
	}

	if period != "month" {
		return nil, status.Error(
			codes.InvalidArgument,
			"budget period must be month",
		)
	}

	budget := service.Budget{
		Category: req.GetCategory(),
		Limit:    req.GetLimit(),
		Period:   period,
	}

	if err := s.service.SetBudget(ctx, budget); err != nil {
		return nil, serviceError("SetBudget", err)
	}

	return budgetToProto(budget), nil
}

func (s *Server) ListBudgets(
	ctx context.Context,
	_ *emptypb.Empty,
) (*pb.ListBudgetsResponse, error) {
	items, err := s.service.ListBudgets(ctx)
	if err != nil {
		return nil, serviceError("ListBudgets", err)
	}

	response := &pb.ListBudgetsResponse{
		Budgets: make([]*pb.Budget, 0, len(items)),
	}

	for _, item := range items {
		response.Budgets = append(
			response.Budgets,
			budgetToProto(item),
		)
	}

	return response, nil
}

func (s *Server) GetReportSummary(
	ctx context.Context,
	req *pb.ReportSummaryRequest,
) (*pb.ReportSummaryResponse, error) {
	from, err := parseDate(req.GetFrom(), "from")
	if err != nil {
		return nil, err
	}

	to, err := parseDate(req.GetTo(), "to")
	if err != nil {
		return nil, err
	}

	if from.After(to) {
		return nil, status.Error(
			codes.InvalidArgument,
			"from must not be after to",
		)
	}

	report, err := s.service.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, serviceError("GetReportSummary", err)
	}

	response := &pb.ReportSummaryResponse{
		From:       report.From,
		To:         report.To,
		Total:      report.Total,
		Categories: make([]*pb.CategorySummary, 0, len(report.Categories)),
	}

	for _, category := range report.Categories {
		response.Categories = append(
			response.Categories,
			&pb.CategorySummary{
				Category: category.Category,
				Amount:   category.Amount,
			},
		)
	}

	return response, nil
}

func (s *Server) ImportTransactions(
	ctx context.Context,
	req *pb.ImportTransactionsRequest,
) (*pb.ImportTransactionsResponse, error) {
	workers := req.GetWorkers()

	if workers < 1 || workers > int32(service.MaxBulkWorkers) {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"workers must be between 1 and %d",
			service.MaxBulkWorkers,
		)
	}

	items := make([]service.BulkTransactionInput, len(req.GetItems()))

	for i, item := range req.GetItems() {
		items[i] = service.BulkTransactionInput{
			Amount:      item.GetAmount(),
			Category:    item.GetCategory(),
			Description: item.GetDescription(),
			Date:        item.GetDate(),
		}
	}

	summary, err := s.service.ImportTransactions(
		ctx,
		items,
		int(workers),
	)
	if err != nil {
		return nil, serviceError("ImportTransactions", err)
	}

	result := &pb.BulkImportSummary{
		Accepted: int64(summary.Accepted),
		Rejected: int64(summary.Rejected),
		Errors:   make([]*pb.BulkImportError, 0, len(summary.Errors)),
	}

	for _, item := range summary.Errors {
		result.Errors = append(result.Errors, &pb.BulkImportError{
			Index: int64(item.Index),
			Error: item.Error,
		})
	}

	return &pb.ImportTransactionsResponse{
		Summary: result,
	}, nil
}

func transactionToProto(tx service.Transaction) *pb.Transaction {
	return &pb.Transaction{
		Id:          int64(tx.ID),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date.Format(dateLayout),
	}
}

func budgetToProto(budget service.Budget) *pb.Budget {
	return &pb.Budget{
		Category: budget.Category,
		Limit:    budget.Limit,
		Period:   budget.Period,
	}
}

func parseDate(value, field string) (time.Time, error) {
	date, err := time.Parse(dateLayout, value)
	if err != nil {
		return time.Time{}, status.Errorf(
			codes.InvalidArgument,
			"%s is required and must have format YYYY-MM-DD",
			field,
		)
	}

	return date, nil
}

func serviceError(operation string, err error) error {
	var validationErr *service.ValidationError

	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(
			codes.DeadlineExceeded,
			"request timed out",
		)

	case errors.Is(err, context.Canceled):
		return status.Error(
			codes.Canceled,
			"request canceled",
		)

	case errors.As(err, &validationErr):
		return status.Error(
			codes.InvalidArgument,
			validationErr.Error(),
		)

	case errors.Is(err, service.ErrBudgetExceeded):
		return status.Error(
			codes.FailedPrecondition,
			"budget exceeded",
		)

	default:
		log.Printf("Ledger %s failed: %v", operation, err)

		return status.Error(
			codes.Internal,
			"internal server error",
		)
	}
}
