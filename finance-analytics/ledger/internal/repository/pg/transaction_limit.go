package pg

import (
	"context"
	"fmt"
	"time"

	"ledger/internal/domain"
)

// AddWithinLimit checks the monthly category total and inserts the
// transaction atomically. A transaction-level advisory lock serializes
// concurrent writes for the same category.
func (r *TransactionRepository) AddWithinLimit(
	ctx context.Context,
	tx domain.Transaction,
	limit float64,
	from time.Time,
	to time.Time,
) (domain.Transaction, error) {
	dbTx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = dbTx.Rollback() }()

	if _, err := dbTx.ExecContext(
		ctx,
		`SELECT pg_advisory_xact_lock(hashtext($1::text))`,
		tx.Category,
	); err != nil {
		return domain.Transaction{}, fmt.Errorf("lock category: %w", err)
	}

	const sumQuery = `
SELECT COALESCE(SUM(amount), 0)
FROM expenses
WHERE category = $1
  AND date >= $2
  AND date < $3
`

	var spent float64

	if err := dbTx.QueryRowContext(
		ctx,
		sumQuery,
		tx.Category,
		from.Format("2006-01-02"),
		to.Format("2006-01-02"),
	).Scan(&spent); err != nil {
		return domain.Transaction{}, fmt.Errorf("calculate category expenses: %w", err)
	}

	if spent+tx.Amount > limit {
		return domain.Transaction{}, fmt.Errorf(
			"%w for %q: total %.2f + amount %.2f > limit %.2f",
			domain.ErrBudgetExceeded,
			tx.Category,
			spent,
			tx.Amount,
			limit,
		)
	}

	const insertQuery = `
INSERT INTO expenses (amount, category, description, date)
VALUES ($1, $2, $3, $4)
RETURNING id, amount, date
`

	if err := dbTx.QueryRowContext(
		ctx,
		insertQuery,
		tx.Amount,
		tx.Category,
		tx.Description,
		tx.Date.Format("2006-01-02"),
	).Scan(&tx.ID, &tx.Amount, &tx.Date); err != nil {
		return domain.Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}

	if err := dbTx.Commit(); err != nil {
		return domain.Transaction{}, fmt.Errorf("commit transaction: %w", err)
	}

	return tx, nil
}
