package service

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/approvals/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Repository interface {
	Create(*model.ApprovalRequest) error
	FindByID(primitive.ObjectID) (*model.ApprovalRequest, error)
	Update(primitive.ObjectID, bson.M) error
	List() []model.ApprovalRequest
}

type Service struct {
	repo Repository
}

func New(repo Repository, _ any) *Service {
	return &Service{repo: repo}
}

func (s *Service) RequestApproval(ctx context.Context, module, reference string, requestedBy primitive.ObjectID) (*model.ApprovalRequest, error) {
	req := &model.ApprovalRequest{ID: primitive.NewObjectID(), Module: module, Reference: reference, Status: model.ApprovalPending, RequestedBy: requestedBy, RequestedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := s.repo.Create(req); err != nil {
		return nil, err
	}
	return req, nil
}

func (s *Service) DecideApproval(ctx context.Context, id primitive.ObjectID, decidedBy primitive.ObjectID, approved bool, reason string) (*model.ApprovalRequest, error) {
	req, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	status := model.ApprovalRejected
	if approved {
		status = model.ApprovalApproved
	}
	patch := bson.M{"status": status, "decidedBy": decidedBy, "reason": reason, "decidedAt": time.Now().UTC()}
	if err := s.repo.Update(id, patch); err != nil {
		return nil, err
	}
	req.Status = status
	req.DecidedBy = &decidedBy
	req.Reason = reason
	req.DecidedAt = func() *time.Time { t := time.Now().UTC(); return &t }()
	return req, nil
}
