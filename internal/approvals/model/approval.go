package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type ApprovalStatus string

const (
	ApprovalPending  ApprovalStatus = "pending"
	ApprovalApproved ApprovalStatus = "approved"
	ApprovalRejected ApprovalStatus = "rejected"
)

type ApprovalRequest struct {
	ID          primitive.ObjectID  `bson:"_id,omitempty" json:"id,omitempty"`
	Module      string              `bson:"module" json:"module"`
	Reference   string              `bson:"reference" json:"reference"`
	Status      ApprovalStatus      `bson:"status" json:"status"`
	RequestedBy primitive.ObjectID  `bson:"requestedBy" json:"requestedBy"`
	RequestedAt time.Time           `bson:"requestedAt" json:"requestedAt"`
	DecidedBy   *primitive.ObjectID `bson:"decidedBy,omitempty" json:"decidedBy,omitempty"`
	DecidedAt   *time.Time          `bson:"decidedAt,omitempty" json:"decidedAt,omitempty"`
	Reason      string              `bson:"reason,omitempty" json:"reason,omitempty"`
	CreatedAt   time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time           `bson:"updatedAt" json:"updatedAt"`
}
