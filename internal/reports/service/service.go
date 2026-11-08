package service

import (
	"context"
	"time"

	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	"github.com/manufacturing-erp/backend/internal/reports/dto"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
)

type Service struct {
	salesRepo     salesrepo.Repository
	purchaseRepo  purchasesrepo.Repository
	inventoryRepo inventoryrepo.Repository
}

func New(salesRepo salesrepo.Repository, purchaseRepo purchasesrepo.Repository, inventoryRepo inventoryrepo.Repository) *Service {
	return &Service{salesRepo: salesRepo, purchaseRepo: purchaseRepo, inventoryRepo: inventoryRepo}
}

func reportQueryParams(filters dto.ReportFilters) query.Params {
	return query.Params{
		Filters:   map[string]string{"from": filters.From, "to": filters.To},
		SortBy:    "createdAt",
		SortOrder: -1,
	}
}

func (s *Service) SalesReport(ctx context.Context, filters dto.ReportFilters) (map[string]any, error) {
	docs, _, err := s.salesRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	rows := filterSalesByRange(docs, filters)
	return map[string]any{"rows": rows, "count": len(rows)}, nil
}
func (s *Service) PurchaseReport(ctx context.Context, filters dto.ReportFilters) (map[string]any, error) {
	docs, _, err := s.purchaseRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	rows := filterPurchasesByRange(docs, filters)
	return map[string]any{"rows": rows, "count": len(rows)}, nil
}
func (s *Service) InventoryReport(ctx context.Context, filters dto.ReportFilters) (map[string]any, error) {
	items, _, err := s.inventoryRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	rows := filterInventoryByRange(items, filters)
	return map[string]any{"rows": rows, "count": len(rows)}, nil
}
func (s *Service) CustomerStatement(ctx context.Context, filters dto.ReportFilters) (map[string]any, error) {
	docs, _, err := s.salesRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	return map[string]any{"rows": filterSalesByRange(docs, filters), "generatedAt": time.Now().UTC()}, nil
}
func (s *Service) SupplierStatement(ctx context.Context, filters dto.ReportFilters) (map[string]any, error) {
	docs, _, err := s.purchaseRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	return map[string]any{"rows": filterPurchasesByRange(docs, filters), "generatedAt": time.Now().UTC()}, nil
}
func (s *Service) ProfitReport(ctx context.Context, filters dto.ReportFilters) (map[string]any, error) {
	docs, _, err := s.salesRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	purchases, _, err := s.purchaseRepo.List(ctx, reportQueryParams(filters))
	if err != nil {
		return nil, err
	}
	salesDocs := filterSalesByRange(docs, filters)
	purchaseDocs := filterPurchasesByRange(purchases, filters)
	revenue := 0.0
	expenses := 0.0
	for _, doc := range salesDocs {
		revenue += doc.TotalAmount
	}
	for _, doc := range purchaseDocs {
		expenses += doc.TotalAmount
	}
	return map[string]any{"revenue": revenue, "expenses": expenses, "profit": revenue - expenses}, nil
}

func filterSalesByRange(docs []salesmodel.SalesDocument, filters dto.ReportFilters) []salesmodel.SalesDocument {
	from, to := parseRange(filters)
	if from.IsZero() && to.IsZero() {
		return docs
	}
	filtered := make([]salesmodel.SalesDocument, 0, len(docs))
	for _, doc := range docs {
		if !withinRange(doc.IssueDate, from, to) {
			continue
		}
		filtered = append(filtered, doc)
	}
	return filtered
}

func filterPurchasesByRange(docs []purchasesmodel.PurchaseDocument, filters dto.ReportFilters) []purchasesmodel.PurchaseDocument {
	from, to := parseRange(filters)
	if from.IsZero() && to.IsZero() {
		return docs
	}
	filtered := make([]purchasesmodel.PurchaseDocument, 0, len(docs))
	for _, doc := range docs {
		if !withinRange(doc.IssueDate, from, to) {
			continue
		}
		filtered = append(filtered, doc)
	}
	return filtered
}

func filterInventoryByRange(items []inventorymodel.InventoryItem, filters dto.ReportFilters) []inventorymodel.InventoryItem {
	from, to := parseRange(filters)
	if from.IsZero() && to.IsZero() {
		return items
	}
	filtered := make([]inventorymodel.InventoryItem, 0, len(items))
	for _, item := range items {
		if !withinRange(item.CreatedAt, from, to) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func parseRange(filters dto.ReportFilters) (time.Time, time.Time) {
	var from, to time.Time
	if filters.From != "" {
		if parsed, err := time.Parse(time.DateOnly, filters.From); err == nil {
			from = parsed
		}
	}
	if filters.To != "" {
		if parsed, err := time.Parse(time.DateOnly, filters.To); err == nil {
			to = parsed.AddDate(0, 0, 1)
		}
	}
	return from, to
}

func withinRange(value time.Time, from, to time.Time) bool {
	if !from.IsZero() && value.Before(from) {
		return false
	}
	if !to.IsZero() && !value.Before(to) {
		return false
	}
	return true
}
