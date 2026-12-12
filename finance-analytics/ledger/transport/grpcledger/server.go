package grpcledger

import (
	"context"
	"log"
	"time"

	pb "ledger/gen/ledger/v1"
	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const dateLayout = "2006-01-02"

type Server struct {
	pb.UnimplementedLedgerServiceServer
	service service.Service
}

var _ pb.LedgerServiceServer = (*Server)(nil)

func NewServer(svc service.Service) *Server {
	return &Server{service: svc}
}

func serverError(operation string, err error) error {
	mapped := ToStatus(err)

	if status.Code(mapped) == codes.Internal {
		log.Printf("Ledger gRPC %s: %v", operation, err)
	}

	return mapped
}

func (s *Server) SetBudget(
	ctx context.Context,
	req *pb.SetBudgetRequest,
) (*pb.SetBudgetResponse, error) {
	if req == nil || req.Budget == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"budget is required",
		)
	}

	budget := service.Budget{
		Category: req.Budget.Category,
		Limit:    req.Budget.Limit,
		Period:   req.Budget.Period,
	}

	if err := s.service.SetBudget(ctx, budget); err != nil {
		return nil, serverError("SetBudget", err)
	}

	return &pb.SetBudgetResponse{}, nil
}

func (s *Server) ListBudgets(
	ctx context.Context,
	_ *pb.ListBudgetsRequest,
) (*pb.ListBudgetsResponse, error) {
	budgets, err := s.service.ListBudgets(ctx)
	if err != nil {
		return nil, serverError("ListBudgets", err)
	}

	result := &pb.ListBudgetsResponse{
		Budgets: make([]*pb.Budget, 0, len(budgets)),
	}

	for _, budget := range budgets {
		result.Budgets = append(result.Budgets, &pb.Budget{
			Category: budget.Category,
			Limit:    budget.Limit,
			Period:   budget.Period,
		})
	}

	return result, nil
}

func (s *Server) AddTransaction(
	ctx context.Context,
	req *pb.AddTransactionRequest,
) (*pb.AddTransactionResponse, error) {
	if req == nil || req.Transaction == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"transaction is required",
		)
	}

	input := req.Transaction

	date, err := time.Parse(dateLayout, input.Date)
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"transaction date must have format YYYY-MM-DD",
		)
	}

	// ID is assigned by storage, never accepted from the caller.
	tx := service.Transaction{
		Amount:      input.Amount,
		Category:    input.Category,
		Description: input.Description,
		Date:        date,
	}

	created, err := s.service.AddTransaction(ctx, tx)
	if err != nil {
		return nil, serverError("AddTransaction", err)
	}

	return &pb.AddTransactionResponse{
		Transaction: transactionToProto(created),
	}, nil
}

func (s *Server) ListTransactions(
	ctx context.Context,
	_ *pb.ListTransactionsRequest,
) (*pb.ListTransactionsResponse, error) {
	transactions, err := s.service.ListTransactions(ctx)
	if err != nil {
		return nil, serverError("ListTransactions", err)
	}

	result := &pb.ListTransactionsResponse{
		Transactions: make([]*pb.Transaction, 0, len(transactions)),
	}

	for _, tx := range transactions {
		result.Transactions = append(
			result.Transactions,
			transactionToProto(tx),
		)
	}

	return result, nil
}

func (s *Server) GetReportSummary(
	ctx context.Context,
	req *pb.GetReportSummaryRequest,
) (*pb.GetReportSummaryResponse, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"report request is required",
		)
	}

	from, err := time.Parse(dateLayout, req.From)
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"from is required and must have format YYYY-MM-DD",
		)
	}

	to, err := time.Parse(dateLayout, req.To)
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"to is required and must have format YYYY-MM-DD",
		)
	}

	if from.After(to) {
		return nil, status.Error(
			codes.InvalidArgument,
			"from must not be after to",
		)
	}

	report, err := s.service.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, serverError("GetReportSummary", err)
	}

	result := &pb.ReportSummary{
		From:       report.From,
		To:         report.To,
		Total:      report.Total,
		Categories: make([]*pb.CategorySummary, 0, len(report.Categories)),
	}

	for _, category := range report.Categories {
		result.Categories = append(
			result.Categories,
			&pb.CategorySummary{
				Category:          category.Category,
				Amount:            category.Amount,
				Budget:            copyFloat64(category.Budget),
				Remaining:         copyFloat64(category.Remaining),
				BudgetUsedPercent: copyFloat64(category.BudgetUsedPercent),
			},
		)
	}

	return &pb.GetReportSummaryResponse{
		Report: result,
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

func copyFloat64(value *float64) *float64 {
	if value == nil {
		return nil
	}

	result := *value
	return &result
}
