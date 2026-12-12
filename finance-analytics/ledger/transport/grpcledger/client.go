package grpcledger

import (
	"context"
	"fmt"
	"time"

	pb "ledger/gen/ledger/v1"
	"ledger/service"
)

type Client struct {
	rpc pb.LedgerServiceClient
}

var _ service.Service = (*Client)(nil)

func NewClient(rpc pb.LedgerServiceClient) *Client {
	return &Client{rpc: rpc}
}

func (c *Client) SetBudget(
	ctx context.Context,
	budget service.Budget,
) error {
	_, err := c.rpc.SetBudget(ctx, &pb.SetBudgetRequest{
		Budget: &pb.Budget{
			Category: budget.Category,
			Limit:    budget.Limit,
			Period:   budget.Period,
		},
	})

	return FromStatus(err)
}

func (c *Client) ListBudgets(
	ctx context.Context,
) ([]service.Budget, error) {
	response, err := c.rpc.ListBudgets(ctx, &pb.ListBudgetsRequest{})
	if err != nil {
		return nil, FromStatus(err)
	}
	if response == nil {
		return nil, fmt.Errorf("Ledger returned an empty budgets response")
	}

	result := make([]service.Budget, 0, len(response.Budgets))

	for _, budget := range response.Budgets {
		if budget == nil {
			return nil, fmt.Errorf("Ledger returned a nil budget")
		}

		result = append(result, service.Budget{
			Category: budget.Category,
			Limit:    budget.Limit,
			Period:   budget.Period,
		})
	}

	return result, nil
}

func (c *Client) AddTransaction(
	ctx context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	response, err := c.rpc.AddTransaction(ctx, &pb.AddTransactionRequest{
		Transaction: transactionToProto(tx),
	})
	if err != nil {
		return service.Transaction{}, FromStatus(err)
	}
	if response == nil {
		return service.Transaction{}, fmt.Errorf(
			"Ledger returned an empty transaction response",
		)
	}

	return transactionFromProto(response.Transaction)
}

func (c *Client) ListTransactions(
	ctx context.Context,
) ([]service.Transaction, error) {
	response, err := c.rpc.ListTransactions(
		ctx,
		&pb.ListTransactionsRequest{},
	)
	if err != nil {
		return nil, FromStatus(err)
	}
	if response == nil {
		return nil, fmt.Errorf("Ledger returned an empty transactions response")
	}

	result := make([]service.Transaction, 0, len(response.Transactions))

	for _, item := range response.Transactions {
		tx, err := transactionFromProto(item)
		if err != nil {
			return nil, err
		}

		result = append(result, tx)
	}

	return result, nil
}

func (c *Client) GetReportSummary(
	ctx context.Context,
	from, to time.Time,
) (service.ReportSummary, error) {
	response, err := c.rpc.GetReportSummary(
		ctx,
		&pb.GetReportSummaryRequest{
			From: from.Format(dateLayout),
			To:   to.Format(dateLayout),
		},
	)
	if err != nil {
		return service.ReportSummary{}, FromStatus(err)
	}
	if response == nil || response.Report == nil {
		return service.ReportSummary{}, fmt.Errorf(
			"Ledger returned an empty report",
		)
	}

	report := response.Report

	result := service.ReportSummary{
		From:       report.From,
		To:         report.To,
		Total:      report.Total,
		Categories: make([]service.CategorySummary, 0, len(report.Categories)),
	}

	for _, category := range report.Categories {
		if category == nil {
			return service.ReportSummary{}, fmt.Errorf(
				"Ledger returned a nil report category",
			)
		}

		result.Categories = append(
			result.Categories,
			service.CategorySummary{
				Category:          category.Category,
				Amount:            category.Amount,
				Budget:            copyFloat64(category.Budget),
				Remaining:         copyFloat64(category.Remaining),
				BudgetUsedPercent: copyFloat64(category.BudgetUsedPercent),
			},
		)
	}

	return result, nil
}

func transactionFromProto(
	tx *pb.Transaction,
) (service.Transaction, error) {
	if tx == nil {
		return service.Transaction{}, fmt.Errorf(
			"Ledger returned a nil transaction",
		)
	}

	date, err := time.Parse(dateLayout, tx.Date)
	if err != nil {
		return service.Transaction{}, fmt.Errorf(
			"Ledger returned an invalid transaction date: %w",
			err,
		)
	}

	id := int(tx.Id)
	if int64(id) != tx.Id {
		return service.Transaction{}, fmt.Errorf(
			"Ledger transaction ID does not fit into int",
		)
	}

	return service.Transaction{
		ID:          id,
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        date,
	}, nil
}
