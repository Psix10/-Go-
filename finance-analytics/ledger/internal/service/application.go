package service

import (
	"ledger/internal/domain"
	appservice "ledger/service"
)

type Application struct {
	*Service
	*ReportService
}

func NewApplication(
	budgets domain.BudgetRepository,
	transactions domain.TransactionRepository,
	reports domain.ReportRepository,
	cache domain.ReportCache,
) *Application {
	writeService := New(budgets, transactions)

	if generation, ok := cache.(domain.ReportCacheGeneration); ok {
		writeService.cacheGeneration = generation
	}

	return &Application{
		Service:       writeService,
		ReportService: NewReportService(reports, cache, budgets),
	}
}

var _ appservice.Service = (*Application)(nil)
