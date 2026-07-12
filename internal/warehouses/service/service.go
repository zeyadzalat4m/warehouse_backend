package service

import (
	"context"
	"strings"

	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	"github.com/manufacturing-erp/backend/internal/warehouses/dto"
	"github.com/manufacturing-erp/backend/internal/warehouses/model"
	"github.com/manufacturing-erp/backend/internal/warehouses/repository"
	warehousevalidator "github.com/manufacturing-erp/backend/internal/warehouses/validator"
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

func (s *Service) Create(ctx context.Context, req dto.CreateWarehouseRequest, auditCtx AuditContext) (*model.Warehouse, error) {
	status := req.Status
	if status == "" {
		status = warehousevalidator.StatusActive
	}
	warehouse := &model.Warehouse{Code: strings.ToUpper(strings.TrimSpace(req.Code)), Name: strings.TrimSpace(req.Name), Location: strings.TrimSpace(req.Location), Status: status}
	if err := s.repo.Create(ctx, warehouse); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Warehouse.Create", warehouse.ID.Hex(), nil, bson.M{"code": warehouse.Code, "name": warehouse.Name})
	return warehouse, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Warehouse, error) {
	warehouse, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return warehouse, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]model.Warehouse, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateWarehouseRequest, auditCtx AuditContext) error {
	oldWarehouse, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.Name != "" {
		patch["name"] = strings.TrimSpace(req.Name)
	}
	if req.Location != "" {
		patch["location"] = strings.TrimSpace(req.Location)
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
	s.record(ctx, auditCtx, "Warehouse.Edit", id.Hex(), bson.M{"code": oldWarehouse.Code, "name": oldWarehouse.Name, "status": oldWarehouse.Status}, patch)
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldWarehouse, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Warehouse.Delete", id.Hex(), bson.M{"code": oldWarehouse.Code, "name": oldWarehouse.Name}, nil)
	return nil
}

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "Warehouse", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
