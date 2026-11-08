package service

import (
	"context"
	"testing"

	"github.com/manufacturing-erp/backend/internal/approvals/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type fakeApprovalRepository struct {
	requests map[primitive.ObjectID]*model.ApprovalRequest
}

func newFakeApprovalRepository() *fakeApprovalRepository {
	return &fakeApprovalRepository{requests: map[primitive.ObjectID]*model.ApprovalRequest{}}
}

func (r *fakeApprovalRepository) Create(_ context.Context, req *model.ApprovalRequest) error {
	r.requests[req.ID] = req
	return nil
}

func (r *fakeApprovalRepository) FindByID(_ context.Context, id primitive.ObjectID) (*model.ApprovalRequest, error) {
	if req, ok := r.requests[id]; ok {
		return req, nil
	}
	return nil, context.DeadlineExceeded
}

func (r *fakeApprovalRepository) UpdateStatus(_ context.Context, id primitive.ObjectID, expected model.ApprovalStatus, patch bson.M) error {
	req := r.requests[id]
	if req == nil {
		return context.DeadlineExceeded
	}
	if req.Status != expected {
		return context.DeadlineExceeded
	}
	if status, ok := patch["status"].(model.ApprovalStatus); ok {
		req.Status = status
	}
	if decidedBy, ok := patch["decidedBy"].(primitive.ObjectID); ok {
		req.DecidedBy = &decidedBy
	}
	if reason, ok := patch["reason"].(string); ok {
		req.Reason = reason
	}
	return nil
}

func (r *fakeApprovalRepository) List(_ context.Context, module string) ([]model.ApprovalRequest, error) {
	items := make([]model.ApprovalRequest, 0, len(r.requests))
	for _, req := range r.requests {
		if module == "" || req.Module == module {
			items = append(items, *req)
		}
	}
	return items, nil
}

func TestRequestApprovalCreatesPendingRequest(t *testing.T) {
	repo := newFakeApprovalRepository()
	svc := New(repo, nil)
	requestedBy := primitive.NewObjectID()

	req, err := svc.RequestApproval(context.Background(), "purchase", "PO-100", requestedBy)
	if err != nil {
		t.Fatalf("request approval failed: %v", err)
	}
	if req.Status != model.ApprovalPending {
		t.Fatalf("expected pending status, got %s", req.Status)
	}
	if req.Module != "purchase" || req.Reference != "PO-100" {
		t.Fatalf("unexpected approval details: %+v", req)
	}
}

func TestDecideApprovalMarksRequestApproved(t *testing.T) {
	repo := newFakeApprovalRepository()
	svc := New(repo, nil)
	requestedBy := primitive.NewObjectID()
	decidedBy := primitive.NewObjectID()

	req, err := svc.RequestApproval(context.Background(), "purchase", "PO-200", requestedBy)
	if err != nil {
		t.Fatalf("request approval failed: %v", err)
	}

	updated, err := svc.DecideApproval(context.Background(), req.ID, decidedBy, true, "looks good", func(context.Context, *model.ApprovalRequest) error { return nil })
	if err != nil {
		t.Fatalf("decide approval failed: %v", err)
	}
	if updated.Status != model.ApprovalApproved {
		t.Fatalf("expected approved status, got %s", updated.Status)
	}
	if updated.Reason != "looks good" {
		t.Fatalf("expected reason to be stored, got %q", updated.Reason)
	}
}
