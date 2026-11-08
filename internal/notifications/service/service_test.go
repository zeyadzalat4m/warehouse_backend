package service

import (
	"context"
	"errors"
	"testing"

	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	"github.com/manufacturing-erp/backend/internal/notifications/dto"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
)

type notificationInventoryRepository struct {
	inventoryrepo.Repository
	err error
}

func (r notificationInventoryRepository) List(context.Context, query.Params) ([]inventorymodel.InventoryItem, int64, error) {
	return nil, 0, r.err
}

type notificationSalesRepository struct {
	salesrepo.Repository
	err error
}

func (r notificationSalesRepository) List(context.Context, query.Params) ([]salesmodel.SalesDocument, int64, error) {
	return nil, 0, r.err
}

type notificationPurchaseRepository struct {
	purchasesrepo.Repository
	err error
}

func (r notificationPurchaseRepository) List(context.Context, query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return nil, 0, r.err
}

func TestSendReturnsRepositoryFailures(t *testing.T) {
	storeErr := errors.New("repository unavailable")
	tests := []struct {
		name string
		svc  *Service
	}{
		{
			name: "inventory",
			svc: New(
				notificationSalesRepository{},
				notificationPurchaseRepository{},
				notificationInventoryRepository{err: storeErr},
			),
		},
		{
			name: "sales",
			svc: New(
				notificationSalesRepository{err: storeErr},
				notificationPurchaseRepository{},
				notificationInventoryRepository{},
			),
		},
		{
			name: "purchases",
			svc: New(
				notificationSalesRepository{},
				notificationPurchaseRepository{err: storeErr},
				notificationInventoryRepository{},
			),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := test.svc.Send(context.Background(), dto.NotificationRequest{Title: "test", Message: "test"})
			if !errors.Is(err, storeErr) {
				t.Fatalf("expected repository error, got %v", err)
			}
			if result != nil {
				t.Fatalf("expected no success-shaped result, got %#v", result)
			}
		})
	}
}
