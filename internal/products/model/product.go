package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Product struct {
	ID               primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	Code             string             `bson:"code" json:"code"`
	Name             string             `bson:"name" json:"name"`
	Category         string             `bson:"category,omitempty" json:"category,omitempty"`
	Unit             string             `bson:"unit,omitempty" json:"unit,omitempty"`
	Description      string             `bson:"description,omitempty" json:"description,omitempty"`
	CostPrice        float64            `bson:"costPrice" json:"costPrice"`
	SellingPrice     float64            `bson:"sellingPrice" json:"sellingPrice"`
	ReorderLevel     int64              `bson:"reorderLevel,omitempty" json:"reorderLevel,omitempty"`
	CurrentStock     int64              `bson:"currentStock" json:"currentStock"`
	LastPurchaseCost float64            `bson:"lastPurchaseCost,omitempty" json:"lastPurchaseCost,omitempty"`
	TrackInventory   bool               `bson:"trackInventory" json:"trackInventory"`
	Status           string             `bson:"status" json:"status"`
	CreatedAt        time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt        time.Time          `bson:"updatedAt" json:"updatedAt"`
	DeletedAt        *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}
