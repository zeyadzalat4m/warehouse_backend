package service

import (
	"context"
	"math"
	"strings"

	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	"github.com/manufacturing-erp/backend/internal/products/dto"
	"github.com/manufacturing-erp/backend/internal/products/model"
	"github.com/manufacturing-erp/backend/internal/products/repository"
	productvalidator "github.com/manufacturing-erp/backend/internal/products/validator"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuditContext struct {
	ActorID   primitive.ObjectID
	IP        string
	UserAgent string
}

type Service struct {
	repo  repository.Repository
	audit *auditsvc.Service
}

func New(repo repository.Repository, audit *auditsvc.Service) *Service {
	return &Service{repo: repo, audit: audit}
}

func (s *Service) Create(ctx context.Context, req dto.CreateProductRequest, auditCtx AuditContext) (*model.Product, error) {
	status := req.Status
	if status == "" {
		status = productvalidator.StatusActive
	}
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" ||
		!validNonNegative(req.CostPrice) || !validNonNegative(req.SellingPrice) ||
		req.ReorderLevel < 0 || !validStatus(status) {
		return nil, apperrors.ErrInvalidRequest
	}
	product := &model.Product{
		Code:             strings.ToUpper(strings.TrimSpace(req.Code)),
		Name:             strings.TrimSpace(req.Name),
		Category:         strings.TrimSpace(req.Category),
		Unit:             strings.TrimSpace(req.Unit),
		Description:      strings.TrimSpace(req.Description),
		CostPrice:        req.CostPrice,
		SellingPrice:     req.SellingPrice,
		ReorderLevel:     req.ReorderLevel,
		CurrentStock:     0,
		LastPurchaseCost: req.CostPrice,
		TrackInventory:   req.TrackInventory,
		Status:           status,
	}
	if err := s.repo.Create(ctx, product); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Product.Create", product.ID.Hex(), nil, bson.M{"code": product.Code, "name": product.Name})
	return product, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Product, error) {
	product, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return product, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]model.Product, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateProductRequest, auditCtx AuditContext) error {
	if (req.CostPrice != nil && !validNonNegative(*req.CostPrice)) ||
		(req.SellingPrice != nil && !validNonNegative(*req.SellingPrice)) ||
		(req.ReorderLevel != nil && *req.ReorderLevel < 0) ||
		(req.Status != "" && !validStatus(req.Status)) ||
		(req.Name != "" && strings.TrimSpace(req.Name) == "") {
		return apperrors.ErrInvalidRequest
	}
	oldProduct, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.Name != "" {
		patch["name"] = strings.TrimSpace(req.Name)
	}
	if req.Category != "" {
		patch["category"] = strings.TrimSpace(req.Category)
	}
	if req.Unit != "" {
		patch["unit"] = strings.TrimSpace(req.Unit)
	}
	if req.Description != "" {
		patch["description"] = strings.TrimSpace(req.Description)
	}
	if req.CostPrice != nil {
		patch["costPrice"] = *req.CostPrice
	}
	if req.SellingPrice != nil {
		patch["sellingPrice"] = *req.SellingPrice
	}
	if req.ReorderLevel != nil {
		patch["reorderLevel"] = *req.ReorderLevel
	}
	if req.TrackInventory != nil {
		patch["trackInventory"] = *req.TrackInventory
	}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if err := s.repo.Update(ctx, id, patch); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return apperrors.ErrConflict
		}
		return err
	}
	s.record(ctx, auditCtx, "Product.Edit", id.Hex(), bson.M{"code": oldProduct.Code, "name": oldProduct.Name, "status": oldProduct.Status}, patch)
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldProduct, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Product.Delete", id.Hex(), bson.M{"code": oldProduct.Code, "name": oldProduct.Name}, nil)
	return nil
}

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "Product", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}

func validNonNegative(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func validStatus(status string) bool {
	return status == productvalidator.StatusActive || status == productvalidator.StatusInactive
}
