package dto

type CreateProductRequest struct {
	Code           string  `json:"code" binding:"required"`
	Name           string  `json:"name" binding:"required"`
	Category       string  `json:"category,omitempty"`
	Unit           string  `json:"unit,omitempty"`
	Description    string  `json:"description,omitempty"`
	CostPrice      float64 `json:"costPrice" binding:"required,gte=0"`
	SellingPrice   float64 `json:"sellingPrice" binding:"required,gte=0"`
	ReorderLevel   int64   `json:"reorderLevel,omitempty" binding:"gte=0"`
	TrackInventory bool    `json:"trackInventory"`
	Status         string  `json:"status,omitempty" binding:"omitempty,oneof=active inactive"`
}

type UpdateProductRequest struct {
	Name           string   `json:"name,omitempty"`
	Category       string   `json:"category,omitempty"`
	Unit           string   `json:"unit,omitempty"`
	Description    string   `json:"description,omitempty"`
	CostPrice      *float64 `json:"costPrice,omitempty" binding:"omitempty,gte=0"`
	SellingPrice   *float64 `json:"sellingPrice,omitempty" binding:"omitempty,gte=0"`
	ReorderLevel   *int64   `json:"reorderLevel,omitempty" binding:"omitempty,gte=0"`
	TrackInventory *bool    `json:"trackInventory,omitempty"`
	Status         string   `json:"status,omitempty" binding:"omitempty,oneof=active inactive"`
}
