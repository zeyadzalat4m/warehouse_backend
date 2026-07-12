package service

import (
	"context"
	"time"

	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	"github.com/manufacturing-erp/backend/internal/notifications/dto"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
)

type Service struct{ salesRepo salesrepo.Repository; purchaseRepo purchasesrepo.Repository; inventoryRepo inventoryrepo.Repository }
func New(salesRepo salesrepo.Repository, purchaseRepo purchasesrepo.Repository, inventoryRepo inventoryrepo.Repository) *Service { return &Service{salesRepo: salesRepo, purchaseRepo: purchaseRepo, inventoryRepo: inventoryRepo} }
func (s *Service) Send(ctx context.Context, req dto.NotificationRequest) map[string]any {
	var notifications []map[string]any
	items, _, _ := s.inventoryRepo.List(ctx, query.Params{})
	for _, item := range items { if item.QuantityOnHand <= item.ReorderLevel { notifications = append(notifications, map[string]any{"type": "low_stock", "productId": item.ProductID.Hex(), "message": "Stock is below reorder level"}) } }
	sales, _, _ := s.salesRepo.List(ctx, query.Params{})
	for _, doc := range sales { if doc.PaymentStatus == "overdue" { notifications = append(notifications, map[string]any{"type": "overdue_invoice", "id": doc.ID.Hex(), "message": "Invoice is overdue"}) } }
	purchases, _, _ := s.purchaseRepo.List(ctx, query.Params{})
	for _, doc := range purchases { if doc.Status == "draft" { notifications = append(notifications, map[string]any{"type": "pending_approval", "id": doc.ID.Hex(), "message": "Purchase document awaits approval"}) } }
	return map[string]any{"sent": true, "title": req.Title, "message": req.Message, "sentAt": time.Now().UTC(), "notifications": notifications}
}
