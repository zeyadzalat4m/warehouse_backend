package dto

type CreateWarehouseRequest struct {
	Code     string `json:"code" binding:"required"`
	Name     string `json:"name" binding:"required"`
	Location string `json:"location,omitempty"`
	Status   string `json:"status,omitempty"`
}

type UpdateWarehouseRequest struct {
	Name     string `json:"name,omitempty"`
	Location string `json:"location,omitempty"`
	Status   string `json:"status,omitempty"`
}
