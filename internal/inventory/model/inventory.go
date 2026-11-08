package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type InventoryTransaction struct {
	ID         primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	Type       string             `bson:"type" json:"type"`
	Reference  string             `bson:"reference" json:"reference"`
	Quantity   int64              `bson:"quantity" json:"quantity"`
	UnitCost   float64            `bson:"unitCost" json:"unitCost"`
	Notes      string             `bson:"notes,omitempty" json:"notes,omitempty"`
	ReservedBy string             `bson:"reservedBy,omitempty" json:"reservedBy,omitempty"`
	ExpiresAt  *time.Time         `bson:"expiresAt,omitempty" json:"expiresAt,omitempty"`
	CreatedAt  time.Time          `bson:"createdAt" json:"createdAt"`
}

type InventoryItem struct {
	ID                primitive.ObjectID     `bson:"_id,omitempty" json:"id,omitempty"`
	ProductID         primitive.ObjectID     `bson:"productId" json:"productId"`
	WarehouseID       primitive.ObjectID     `bson:"warehouseId" json:"warehouseId"`
	QuantityOnHand    int64                  `bson:"quantityOnHand" json:"quantityOnHand"`
	AvailableQuantity int64                  `bson:"availableQuantity" json:"availableQuantity"`
	ReservedQuantity  int64                  `bson:"reservedQuantity" json:"reservedQuantity"`
	DamagedQuantity   int64                  `bson:"damagedQuantity" json:"damagedQuantity"`
	ReturnedQuantity  int64                  `bson:"returnedQuantity" json:"returnedQuantity"`
	ReorderLevel      int64                  `bson:"reorderLevel,omitempty" json:"reorderLevel,omitempty"`
	AverageCost       float64                `bson:"averageCost" json:"averageCost"`
	Status            string                 `bson:"status" json:"status"`
	Transactions      []InventoryTransaction `bson:"transactions,omitempty" json:"transactions,omitempty"`
	CreatedAt         time.Time              `bson:"createdAt" json:"createdAt"`
	UpdatedAt         time.Time              `bson:"updatedAt" json:"updatedAt"`
	DeletedAt         *time.Time             `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}

type InventoryOperation struct {
	ID          primitive.ObjectID `bson:"_id,omitempty"`
	ActorID     primitive.ObjectID `bson:"actorId"`
	KeyHash     string             `bson:"keyHash"`
	RequestHash string             `bson:"requestHash"`
	Result      *InventoryItem     `bson:"result,omitempty"`
	CreatedAt   time.Time          `bson:"createdAt"`
}
