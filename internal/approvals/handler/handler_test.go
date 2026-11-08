package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
)

func TestRespondErrorReturnsInvalidRequestDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)

	respondError(context, fmt.Errorf("%w: insufficient inventory for product item in warehouse main: requested 10, available 3", apperrors.ErrInvalidRequest))

	var body struct {
		Success bool     `json:"success"`
		Message string   `json:"message"`
		Errors  []string `json:"errors"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if body.Message != "insufficient inventory for product item in warehouse main: requested 10, available 3" {
		t.Fatalf("expected detailed message, got %q", body.Message)
	}
	if len(body.Errors) != 1 || body.Errors[0] != body.Message {
		t.Fatalf("expected matching error details, got %#v", body.Errors)
	}
}
