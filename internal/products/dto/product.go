package dto

type CreateProductRequest struct {
	Code           string  `json:"code" binding:"required"`
	Name           string  `json:"name" binding:"required"`
	Category       string  `json:"category,omitempty"`
	Unit           string  `json:"unit,omitempty"`
	Description    string  `json:"description,omitempty"`
	CostPrice      float64 `json:"costPrice" binding:"required"`
	SellingPrice   float64 `json:"sellingPrice" binding:"required"`
	ReorderLevel   int64   `json:"reorderLevel,omitempty"`
	TrackInventory bool    `json:"trackInventory"`
	Status         string  `json:"status,omitempty"`
}

type UpdateProductRequest struct {
	Name           string   `json:"name,omitempty"`
	Category       string   `json:"category,omitempty"`
	Unit           string   `json:"unit,omitempty"`
	Description    string   `json:"description,omitempty"`
	CostPrice      *float64 `json:"costPrice,omitempty"`
	SellingPrice   *float64 `json:"sellingPrice,omitempty"`
	ReorderLevel   *int64   `json:"reorderLevel,omitempty"`
	TrackInventory *bool    `json:"trackInventory,omitempty"`
	Status         string   `json:"status,omitempty"`
}
