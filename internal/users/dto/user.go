package dto

import "go.mongodb.org/mongo-driver/bson/primitive"

type RegisterRequest struct {
	Email     string `json:"email" binding:"required,email,max=160"`
	Password  string `json:"password" binding:"required,min=10,max=128"`
	FirstName string `json:"firstName" binding:"required,max=80"`
	LastName  string `json:"lastName" binding:"required,max=80"`
}

type CreateUserRequest struct {
	Email      string               `json:"email" binding:"required,email,max=160"`
	Password   string               `json:"password" binding:"required,min=10,max=128"`
	FirstName  string               `json:"firstName" binding:"required,max=80"`
	LastName   string               `json:"lastName" binding:"required,max=80"`
	Department string               `json:"department" binding:"omitempty,max=120"`
	Branch     string               `json:"branch" binding:"omitempty,max=120"`
	Status     string               `json:"status" binding:"omitempty,oneof=active inactive suspended"`
	RoleIDs    []primitive.ObjectID `json:"roleIds"`
}

type UpdateUserRequest struct {
	FirstName  string               `json:"firstName" binding:"omitempty,max=80"`
	LastName   string               `json:"lastName" binding:"omitempty,max=80"`
	Department string               `json:"department" binding:"omitempty,max=120"`
	Branch     string               `json:"branch" binding:"omitempty,max=120"`
	Status     string               `json:"status" binding:"omitempty,oneof=active inactive suspended"`
	RoleIDs    []primitive.ObjectID `json:"roleIds"`
}
