package dto

import "go.mongodb.org/mongo-driver/bson/primitive"

type CreateInventoryRequest struct {
	ProductID      primitive.ObjectID `json:"productId" binding:"required"`
	WarehouseID    primitive.ObjectID `json:"warehouseId" binding:"required"`
	QuantityOnHand int64              `json:"quantityOnHand" binding:"required"`
	ReorderLevel   int64              `json:"reorderLevel,omitempty" binding:"gte=0"`
	Status         string             `json:"status,omitempty" binding:"omitempty,oneof=active inactive"`
}

type UpdateInventoryRequest struct {
	QuantityOnHand *int64 `json:"quantityOnHand,omitempty"`
	ReorderLevel   *int64 `json:"reorderLevel,omitempty" binding:"omitempty,gte=0"`
	Status         string `json:"status,omitempty" binding:"omitempty,oneof=active inactive"`
}

type AdjustStockRequest struct {
	ProductID   primitive.ObjectID `json:"productId" binding:"required"`
	WarehouseID primitive.ObjectID `json:"warehouseId" binding:"required"`
	Delta       int64              `json:"delta" binding:"required,ne=0"`
	Reason      string             `json:"reason,omitempty"`
}

type TransferStockRequest struct {
	ProductID       primitive.ObjectID `json:"productId" binding:"required"`
	FromWarehouseID primitive.ObjectID `json:"fromWarehouseId" binding:"required"`
	ToWarehouseID   primitive.ObjectID `json:"toWarehouseId" binding:"required"`
	Quantity        int64              `json:"quantity" binding:"required,gt=0"`
	Reason          string             `json:"reason,omitempty"`
}
