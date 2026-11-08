package service

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/audit/model"
	"github.com/manufacturing-erp/backend/internal/audit/repository"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Service struct {
	repo repository.Repository
}

func New(repo repository.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Record(ctx context.Context, actorID *primitive.ObjectID, action, entity, entityID, ip, userAgent string, oldValue, newValue bson.M) error {
	return s.repo.Log(ctx, model.AuditLog{
		ID:         primitive.NewObjectID(),
		ActorID:    actorID,
		Action:     action,
		Entity:     entity,
		EntityID:   entityID,
		OldValue:   oldValue,
		NewValue:   newValue,
		IP:         ip,
		UserAgent:  userAgent,
		Device:     userAgent,
		OccurredAt: time.Now().UTC(),
	})
}
