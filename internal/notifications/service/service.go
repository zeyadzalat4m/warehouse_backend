package service

import (
	"context"
	"fmt"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	"github.com/manufacturing-erp/backend/internal/notifications/dto"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Service struct {
	salesRepo     salesrepo.Repository
	purchaseRepo  purchasesrepo.Repository
	inventoryRepo inventoryrepo.Repository
	financialRepo interface {
		AllocatedAmountsByDirection(context.Context, accountsmodel.PaymentDirection) (map[primitive.ObjectID]float64, error)
	}
}

func New(salesRepo salesrepo.Repository, purchaseRepo purchasesrepo.Repository, inventoryRepo inventoryrepo.Repository, financialRepos ...interface {
	AllocatedAmountsByDirection(context.Context, accountsmodel.PaymentDirection) (map[primitive.ObjectID]float64, error)
}) *Service {
	svc := &Service{salesRepo: salesRepo, purchaseRepo: purchaseRepo, inventoryRepo: inventoryRepo}
	if len(financialRepos) > 0 {
		svc.financialRepo = financialRepos[0]
	}
	return svc
}
func (s *Service) Send(ctx context.Context, req dto.NotificationRequest) (map[string]any, error) {
	var notifications []map[string]any
	items, _, err := s.inventoryRepo.List(ctx, query.Params{})
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.QuantityOnHand <= item.ReorderLevel {
			notifications = append(notifications, map[string]any{"type": "low_stock", "productId": item.ProductID.Hex(), "message": "Stock is below reorder level"})
		}
	}
	sales, _, err := s.salesRepo.List(ctx, query.Params{})
	if err != nil {
		return nil, err
	}
	purchases, _, err := s.purchaseRepo.List(ctx, query.Params{})
	if err != nil {
		return nil, err
	}
	if s.financialRepo == nil {
		return nil, fmt.Errorf("accounts repository is required to calculate overdue sales")
	}
	allocations, err := s.financialRepo.AllocatedAmountsByDirection(ctx, accountsmodel.PaymentDirectionIncoming)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for _, doc := range sales {
		if (doc.Status == "approved" || doc.Status == "invoiced") &&
			doc.DocType != "return" &&
			doc.TotalAmount-allocations[doc.ID] > 1e-8 &&
			!doc.DueDate.IsZero() && doc.DueDate.Before(now) {
			notifications = append(notifications, map[string]any{"type": "overdue_invoice", "id": doc.ID.Hex(), "message": "Invoice is overdue"})
		}
	}
	for _, doc := range purchases {
		if doc.Status == "draft" {
			notifications = append(notifications, map[string]any{"type": "pending_approval", "id": doc.ID.Hex(), "message": "Purchase document awaits approval"})
		}
	}
	return map[string]any{"sent": true, "title": req.Title, "message": req.Message, "sentAt": time.Now().UTC(), "notifications": notifications}, nil
}
