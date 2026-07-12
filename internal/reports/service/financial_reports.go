package service

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/reports/dto"
	"github.com/manufacturing-erp/backend/pkg/query"
)

func (s *Service) BalanceSheet(ctx context.Context, filters dto.ReportFilters) map[string]any {
	entries, _, _ := s.salesRepo.List(ctx, query.Params{})
	_ = entries
	return map[string]any{"generatedAt": time.Now().UTC(), "assets": 0.0, "liabilities": 0.0, "equity": 0.0}
}

func (s *Service) TrialBalanceReport(ctx context.Context, filters dto.ReportFilters) map[string]any {
	return map[string]any{"generatedAt": time.Now().UTC(), "rows": []map[string]any{}}
}

func (s *Service) AgingReport(ctx context.Context, filters dto.ReportFilters) map[string]any {
	return map[string]any{"generatedAt": time.Now().UTC(), "rows": []map[string]any{}}
}
