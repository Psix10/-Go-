package service

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"ledger/internal/domain"
)

const (
	reportCacheTTL      = 30 * time.Second
	reportCacheTimeout  = time.Second
	reportHeartbeatTime = 400 * time.Millisecond
)

type ReportService struct {
	repository domain.ReportRepository
	cache      domain.ReportCache
}

func NewReportService(
	repository domain.ReportRepository,
	cache domain.ReportCache,
) *ReportService {
	return &ReportService{
		repository: repository,
		cache:      cache,
	}
}

func (s *ReportService) GetReportSummary(
	ctx context.Context,
	from time.Time,
	to time.Time,
) (domain.ReportSummary, error) {
	if err := ctx.Err(); err != nil {
		return domain.ReportSummary{}, err
	}

	fromDate := from.Format("2006-01-02")
	toDate := to.Format("2006-01-02")

	if fromDate > toDate {
		return domain.ReportSummary{}, fmt.Errorf("from must not be after to")
	}

	key := "report:summary:" + fromDate + ":" + toDate

	if s.cache != nil {
		cacheCtx, cancel := context.WithTimeout(ctx, reportCacheTimeout)
		report, found, err := s.cache.Get(cacheCtx, key)
		cancel()

		if ctx.Err() != nil {
			return domain.ReportSummary{}, ctx.Err()
		}

		switch {
		case err != nil:
			log.Printf("report cache read failed: %v", err)

		case found:
			log.Printf("report cache HIT: %s", key)
			return report, nil

		default:
			log.Printf("report cache MISS: %s", key)
		}
	}

	categories, err := s.calculateCategories(ctx, from, to)
	if err != nil {
		return domain.ReportSummary{}, err
	}

	report := domain.ReportSummary{
		From:       fromDate,
		To:         toDate,
		Categories: categories,
	}

	for _, category := range categories {
		report.Total += category.Amount
	}

	if err := ctx.Err(); err != nil {
		return domain.ReportSummary{}, err
	}

	if s.cache != nil {
		cacheCtx, cancel := context.WithTimeout(ctx, reportCacheTimeout)
		err := s.cache.Set(cacheCtx, key, report, reportCacheTTL)
		cancel()

		if ctx.Err() != nil {
			return domain.ReportSummary{}, ctx.Err()
		}

		if err != nil {
			log.Printf("report cache write failed: %v", err)
		} else {
			log.Printf("report cache SET: %s, TTL=30s", key)
		}
	}

	if err := ctx.Err(); err != nil {
		return domain.ReportSummary{}, err
	}

	return report, nil
}

func (s *ReportService) calculateCategories(
	ctx context.Context,
	from time.Time,
	to time.Time,
) ([]domain.CategorySummary, error) {
	stopHeartbeat := startReportHeartbeat(ctx)
	defer stopHeartbeat()

	log.Println("report calculation started")

	names, err := s.repository.ListCategoriesBetween(ctx, from, to)

	if ctx.Err() != nil {
		log.Printf("report calculation canceled: %v", ctx.Err())
		return nil, ctx.Err()
	}

	if err != nil {
		return nil, fmt.Errorf("list report categories: %w", err)
	}

	type categoryResult struct {
		amount float64
		err    error
	}

	results := make([]categoryResult, len(names))

	var wg sync.WaitGroup

	for i, category := range names {
		if ctx.Err() != nil {
			break
		}

		wg.Add(1)

		go func(index int, name string) {
			defer wg.Done()

			if err := ctx.Err(); err != nil {
				results[index].err = err
				return
			}

			amount, err := s.repository.SumCategoryBetween(ctx, name, from, to)

			results[index] = categoryResult{
				amount: amount,
				err:    err,
			}
		}(i, category)
	}

	wg.Wait()

	if err := ctx.Err(); err != nil {
		log.Printf("report calculation canceled; workers finished: %v", err)
		return nil, err
	}

	categories := make([]domain.CategorySummary, 0, len(names))

	for i, category := range names {
		if results[i].err != nil {
			return nil, fmt.Errorf(
				"calculate report category %q: %w",
				category,
				results[i].err,
			)
		}

		categories = append(categories, domain.CategorySummary{
			Category: category,
			Amount:   results[i].amount,
		})
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	log.Printf("report calculation finished: categories=%d", len(categories))

	return categories, nil
}

func startReportHeartbeat(ctx context.Context) func() {
	stop := make(chan struct{})
	finished := make(chan struct{})

	go func() {
		ticker := time.NewTicker(reportHeartbeatTime)

		defer close(finished)
		defer func() {
			ticker.Stop()
			log.Println("report heartbeat stopped")
		}()

		for {
			select {
			case <-ctx.Done():
				return

			case <-stop:
				return

			case <-ticker.C:
				log.Println("report calculation in progress")
			}
		}
	}()

	return func() {
		close(stop)
		<-finished
	}
}
