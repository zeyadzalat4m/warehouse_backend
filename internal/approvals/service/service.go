package service

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/approvals/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Repository interface {
	Create(context.Context, *model.ApprovalRequest) error
	FindByID(context.Context, primitive.ObjectID) (*model.ApprovalRequest, error)
	UpdateStatus(context.Context, primitive.ObjectID, model.ApprovalStatus, bson.M) error
	List(context.Context, string) ([]model.ApprovalRequest, error)
}

type Service struct {
	repo   Repository
	client *mongo.Client
}

func New(repo Repository, client *mongo.Client) *Service {
	return &Service{repo: repo, client: client}
}

func (s *Service) RequestApproval(ctx context.Context, module, reference string, requestedBy primitive.ObjectID) (*model.ApprovalRequest, error) {
	if module == "" || reference == "" || requestedBy.IsZero() {
		return nil, apperrors.ErrInvalidRequest
	}
	now := time.Now().UTC()
	req := &model.ApprovalRequest{ID: primitive.NewObjectID(), Module: module, Reference: reference, Status: model.ApprovalPending, RequestedBy: requestedBy, RequestedAt: now, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.Create(ctx, req); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	return req, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.ApprovalRequest, error) {
	req, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return req, err
}

func (s *Service) List(ctx context.Context, module string) ([]model.ApprovalRequest, error) {
	return s.repo.List(ctx, module)
}

func (s *Service) DecideApproval(ctx context.Context, id primitive.ObjectID, decidedBy primitive.ObjectID, approved bool, reason string, apply func(context.Context, *model.ApprovalRequest) error) (*model.ApprovalRequest, error) {
	if decidedBy.IsZero() {
		return nil, apperrors.ErrInvalidRequest
	}
	var decided *model.ApprovalRequest
	err := s.withTransaction(ctx, func(tx context.Context) error {
		req, err := s.FindByID(tx, id)
		if err != nil {
			return err
		}
		if req.Status != model.ApprovalPending {
			expected := model.ApprovalRejected
			if approved {
				expected = model.ApprovalApproved
			}
			if req.Status == expected && req.DecidedBy != nil && *req.DecidedBy == decidedBy {
				decided = req
				return nil
			}
			return apperrors.ErrConflict
		}
		status := model.ApprovalRejected
		if approved {
			status = model.ApprovalApproved
			if apply == nil {
				return apperrors.ErrInvalidRequest
			}
			if err := apply(tx, req); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		patch := bson.M{"status": status, "decidedBy": decidedBy, "reason": reason, "decidedAt": now, "updatedAt": now}
		if err := s.repo.UpdateStatus(tx, id, model.ApprovalPending, patch); err != nil {
			return err
		}
		req.Status = status
		req.DecidedBy = &decidedBy
		req.Reason = reason
		req.DecidedAt = &now
		req.UpdatedAt = now
		decided = req
		return nil
	})
	if err != nil {
		return nil, err
	}
	return decided, nil
}

func (s *Service) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.client == nil {
		return fn(ctx)
	}
	session, err := s.client.StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		return nil, fn(sc)
	})
	return err
}
