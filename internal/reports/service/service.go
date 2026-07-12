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
func (s *Service) SalesReport(ctx context.Context, filters dto.ReportFilters) map[string]any {
	docs, _, _ := s.salesRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
	return map[string]any{"rows": filterSalesByRange(docs, filters), "count": len(filterSalesByRange(docs, filters))}
}
func (s *Service) PurchaseReport(ctx context.Context, filters dto.ReportFilters) map[string]any {
	docs, _, _ := s.purchaseRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
	return map[string]any{"rows": filterPurchasesByRange(docs, filters), "count": len(filterPurchasesByRange(docs, filters))}
}
func (s *Service) InventoryReport(ctx context.Context, filters dto.ReportFilters) map[string]any {
	items, _, _ := s.inventoryRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
	return map[string]any{"rows": filterInventoryByRange(items, filters), "count": len(filterInventoryByRange(items, filters))}
}
func (s *Service) CustomerStatement(ctx context.Context, filters dto.ReportFilters) map[string]any {
	docs, _, _ := s.salesRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
	return map[string]any{"rows": filterSalesByRange(docs, filters), "generatedAt": time.Now().UTC()}
}
func (s *Service) SupplierStatement(ctx context.Context, filters dto.ReportFilters) map[string]any {
	docs, _, _ := s.purchaseRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
	return map[string]any{"rows": filterPurchasesByRange(docs, filters), "generatedAt": time.Now().UTC()}
}
func (s *Service) ProfitReport(ctx context.Context, filters dto.ReportFilters) map[string]any {
	docs, _, _ := s.salesRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
	purchases, _, _ := s.purchaseRepo.List(ctx, query.Params{Filters: map[string]string{"from": filters.From, "to": filters.To}})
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
	return map[string]any{"revenue": revenue, "expenses": expenses, "profit": revenue - expenses}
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
			to = parsed.Add(24*time.Hour - time.Second)
		}
	}
	return from, to
}

func withinRange(value time.Time, from, to time.Time) bool {
	if !from.IsZero() && value.Before(from) {
		return false
	}
	if !to.IsZero() && value.After(to) {
		return false
	}
	return true
}
