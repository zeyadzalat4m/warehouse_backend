package dto

type CreateRoleRequest struct {
	Name        string   `json:"name" binding:"required,max=120"`
	Description string   `json:"description" binding:"omitempty,max=300"`
	Permissions []string `json:"permissions" binding:"required,min=1"`
}

type UpdateRoleRequest struct {
	Name        string   `json:"name" binding:"omitempty,max=120"`
	Description string   `json:"description" binding:"omitempty,max=300"`
	Permissions []string `json:"permissions" binding:"omitempty,min=1"`
}
