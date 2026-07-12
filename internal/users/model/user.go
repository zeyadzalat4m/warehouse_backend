package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type User struct {
	ID               primitive.ObjectID   `bson:"_id,omitempty" json:"id"`
	Email            string               `bson:"email" json:"email"`
	PasswordHash     string               `bson:"passwordHash" json:"-"`
	FirstName        string               `bson:"firstName" json:"firstName"`
	LastName         string               `bson:"lastName" json:"lastName"`
	Department       string               `bson:"department,omitempty" json:"department,omitempty"`
	Branch           string               `bson:"branch,omitempty" json:"branch,omitempty"`
	Status           string               `bson:"status" json:"status"`
	EmailVerifiedAt  *time.Time           `bson:"emailVerifiedAt,omitempty" json:"emailVerifiedAt,omitempty"`
	FailedLoginCount int                  `bson:"failedLoginCount" json:"-"`
	LockedUntil      *time.Time           `bson:"lockedUntil,omitempty" json:"lockedUntil,omitempty"`
	RoleIDs          []primitive.ObjectID `bson:"roleIds" json:"roleIds"`
	CreatedAt        time.Time            `bson:"createdAt" json:"createdAt"`
	UpdatedAt        time.Time            `bson:"updatedAt" json:"updatedAt"`
	DeletedAt        *time.Time           `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}
