package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Pagination struct {
	Page       int64 `json:"page,omitempty"`
	Limit      int64 `json:"limit,omitempty"`
	Total      int64 `json:"total,omitempty"`
	TotalPages int64 `json:"totalPages,omitempty"`
}

type Envelope struct {
	Success    bool        `json:"success"`
	Message    string      `json:"message"`
	Data       any         `json:"data,omitempty"`
	Pagination *Pagination `json:"pagination,omitempty"`
	Errors     []string    `json:"errors"`
}

func OK(c *gin.Context, message string, data any) {
	c.JSON(http.StatusOK, Envelope{Success: true, Message: message, Data: data, Errors: []string{}})
}

func Created(c *gin.Context, message string, data any) {
	c.JSON(http.StatusCreated, Envelope{Success: true, Message: message, Data: data, Errors: []string{}})
}

func List(c *gin.Context, message string, data any, page Pagination) {
	c.JSON(http.StatusOK, Envelope{Success: true, Message: message, Data: data, Pagination: &page, Errors: []string{}})
}

func Error(c *gin.Context, status int, message string, errors ...string) {
	if len(errors) == 0 {
		errors = []string{message}
	}
	c.JSON(status, Envelope{Success: false, Message: message, Errors: errors})
}
