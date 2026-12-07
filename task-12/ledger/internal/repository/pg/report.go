package pg

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"ledger/internal/domain"
)

type ReportRepository struct {
	db *sql.DB
}

func NewReportRepository(db *sql.DB) *ReportRepository {
	return &ReportRepository{db: db}
}

var _ domain.ReportRepository = (*ReportRepository)(nil)

func (r *ReportRepository) SumByCategoryBetween(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]domain.CategorySummary, error) {
	const query = `
		SELECT category, SUM(amount)
		FROM expenses
		WHERE date >= $1::date AND date <= $2::date
		GROUP BY category
		ORDER BY category
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		from.Format("2006-01-02"),
		to.Format("2006-01-02"),
	)
	if err != nil {
		return nil, fmt.Errorf("query report summary: %w", err)
	}
	defer rows.Close()

	result := make([]domain.CategorySummary, 0)

	for rows.Next() {
		var item domain.CategorySummary

		if err := rows.Scan(
			&item.Category,
			&item.Amount,
		); err != nil {
			return nil, fmt.Errorf("scan report category: %w", err)
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate report categories: %w", err)
	}

	return result, nil
}

func (r *ReportRepository) ListCategoriesBetween(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	const query = `
		SELECT DISTINCT category
		FROM expenses
		WHERE date >= $1::date AND date <= $2::date
		ORDER BY category
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		from.Format("2006-01-02"),
		to.Format("2006-01-02"),
	)
	if err != nil {
		return nil, fmt.Errorf("query report categories: %w", err)
	}
	defer rows.Close()

	categories := make([]string, 0)

	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		var category string

		if err := rows.Scan(&category); err != nil {
			return nil, fmt.Errorf("scan report category name: %w", err)
		}

		categories = append(categories, category)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate report category names: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return categories, nil
}

func (r *ReportRepository) SumCategoryBetween(
	ctx context.Context,
	category string,
	from time.Time,
	to time.Time,
) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	const query = `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE category = $1
		  AND date >= $2::date
		  AND date <= $3::date
	`

	var amount float64

	err := r.db.QueryRowContext(
		ctx,
		query,
		category,
		from.Format("2006-01-02"),
		to.Format("2006-01-02"),
	).Scan(&amount)
	if err != nil {
		return 0, fmt.Errorf(
			"sum report category %q: %w",
			category,
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	return amount, nil
}
