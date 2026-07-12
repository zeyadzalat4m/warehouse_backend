package dto

import "go.mongodb.org/mongo-driver/bson/primitive"

type CreateInventoryRequest struct {
	ProductID      primitive.ObjectID `json:"productId" binding:"required"`
	WarehouseID    primitive.ObjectID `json:"warehouseId" binding:"required"`
	QuantityOnHand int64              `json:"quantityOnHand" binding:"required"`
	ReorderLevel   int64              `json:"reorderLevel,omitempty"`
	Status         string             `json:"status,omitempty"`
}

type UpdateInventoryRequest struct {
	QuantityOnHand *int64 `json:"quantityOnHand,omitempty"`
	ReorderLevel   *int64 `json:"reorderLevel,omitempty"`
	Status         string `json:"status,omitempty"`
}
