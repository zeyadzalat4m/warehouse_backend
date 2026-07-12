package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AuditLog struct {
	ID         primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	ActorID    *primitive.ObjectID `bson:"actorId,omitempty" json:"actorId,omitempty"`
	Action     string              `bson:"action" json:"action"`
	Entity     string              `bson:"entity" json:"entity"`
	EntityID   string              `bson:"entityId" json:"entityId"`
	OldValue   bson.M              `bson:"oldValue,omitempty" json:"oldValue,omitempty"`
	NewValue   bson.M              `bson:"newValue,omitempty" json:"newValue,omitempty"`
	IP         string              `bson:"ip" json:"ip"`
	UserAgent  string              `bson:"userAgent" json:"userAgent"`
	Device     string              `bson:"device" json:"device"`
	OccurredAt time.Time           `bson:"occurredAt" json:"occurredAt"`
}
