package model

import "time"

type Permission struct {
	Code        string    `bson:"_id" json:"code"`
	Module      string    `bson:"module" json:"module"`
	Action      string    `bson:"action" json:"action"`
	Description string    `bson:"description" json:"description"`
	CreatedAt   time.Time `bson:"createdAt" json:"createdAt"`
}
