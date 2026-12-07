package ledgerclient

import (
	"context"
	"fmt"
	"time"

	pb "gateway/ledger/v1"
	"ledger/service"

	"google.golang.org/protobuf/types/known/emptypb"
)

const dateLayout = "2006-01-02"

var _ service.Service = (*Client)(nil)

func (c *Client) SetBudget(
	ctx context.Context,
	budget service.Budget,
) error {
	_, err := c.ledger.SetBudget(ctx, &pb.CreateBudgetRequest{
		Category: budget.Category,
		Limit:    budget.Limit,
		Period:   budget.Period,
	})

	return err
}

func (c *Client) ListBudgets(
	ctx context.Context,
) ([]service.Budget, error) {
	response, err := c.ledger.ListBudgets(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}

	items := make([]service.Budget, 0, len(response.GetBudgets()))

	for _, item := range response.GetBudgets() {
		items = append(items, service.Budget{
			Category: item.GetCategory(),
			Limit:    item.GetLimit(),
			Period:   item.GetPeriod(),
		})
	}

	return items, nil
}

func (c *Client) AddTransaction(
	ctx context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	response, err := c.ledger.AddTransaction(
		ctx,
		&pb.CreateTransactionRequest{
			Amount:      tx.Amount,
			Category:    tx.Category,
			Description: tx.Description,
			Date:        tx.Date.Format(dateLayout),
		},
	)
	if err != nil {
		return service.Transaction{}, err
	}

	return transactionFromProto(response)
}

func (c *Client) ListTransactions(
	ctx context.Context,
) ([]service.Transaction, error) {
	response, err := c.ledger.ListTransactions(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}

	items := make(
		[]service.Transaction,
		0,
		len(response.GetTransactions()),
	)

	for _, item := range response.GetTransactions() {
		tx, err := transactionFromProto(item)
		if err != nil {
			return nil, err
		}

		items = append(items, tx)
	}

	return items, nil
}

func (c *Client) GetReportSummary(
	ctx context.Context,
	from time.Time,
	to time.Time,
) (service.ReportSummary, error) {
	response, err := c.ledger.GetReportSummary(
		ctx,
		&pb.ReportSummaryRequest{
			From: from.Format(dateLayout),
			To:   to.Format(dateLayout),
		},
	)
	if err != nil {
		return service.ReportSummary{}, err
	}

	report := service.ReportSummary{
		From:  response.GetFrom(),
		To:    response.GetTo(),
		Total: response.GetTotal(),
		Categories: make(
			[]service.CategorySummary,
			0,
			len(response.GetCategories()),
		),
	}

	for _, item := range response.GetCategories() {
		report.Categories = append(
			report.Categories,
			service.CategorySummary{
				Category: item.GetCategory(),
				Amount:   item.GetAmount(),
			},
		)
	}

	return report, nil
}

func (c *Client) ImportTransactions(
	ctx context.Context,
	items []service.BulkTransactionInput,
	workers int,
) (service.BulkImportSummary, error) {
	empty := service.BulkImportSummary{
		Errors: make([]service.BulkImportError, 0),
	}

	// Validate before narrowing int to int32.
	if workers < 1 || workers > service.MaxBulkWorkers {
		return empty, &service.ValidationError{
			Err: fmt.Errorf(
				"workers must be between 1 and %d",
				service.MaxBulkWorkers,
			),
		}
	}

	request := &pb.ImportTransactionsRequest{
		Workers: int32(workers),
		Items: make(
			[]*pb.CreateTransactionRequest,
			len(items),
		),
	}

	for i, item := range items {
		request.Items[i] = &pb.CreateTransactionRequest{
			Amount:      item.Amount,
			Category:    item.Category,
			Description: item.Description,
			Date:        item.Date,
		}
	}

	response, err := c.ledger.ImportTransactions(ctx, request)
	if err != nil {
		// No authoritative partial result was received.
		// The zero value must not be interpreted as "nothing was saved".
		return empty, err
	}

	result := response.GetSummary()
	if result == nil {
		return empty, fmt.Errorf(
			"Ledger returned a bulk response without summary",
		)
	}

	summary := service.BulkImportSummary{
		Accepted: int(result.GetAccepted()),
		Rejected: int(result.GetRejected()),
		Errors: make(
			[]service.BulkImportError,
			0,
			len(result.GetErrors()),
		),
	}

	for _, item := range result.GetErrors() {
		summary.Errors = append(
			summary.Errors,
			service.BulkImportError{
				Index: int(item.GetIndex()),
				Error: item.GetError(),
			},
		)
	}

	return summary, nil
}

func transactionFromProto(
	tx *pb.Transaction,
) (service.Transaction, error) {
	if tx == nil {
		return service.Transaction{}, fmt.Errorf(
			"Ledger returned an empty transaction",
		)
	}

	date, err := time.Parse(dateLayout, tx.GetDate())
	if err != nil {
		return service.Transaction{}, fmt.Errorf(
			"Ledger returned an invalid transaction date: %w",
			err,
		)
	}

	id := int(tx.GetId())
	if int64(id) != tx.GetId() {
		return service.Transaction{}, fmt.Errorf(
			"Ledger transaction ID does not fit into int",
		)
	}

	return service.Transaction{
		ID:          id,
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        date,
	}, nil
}
