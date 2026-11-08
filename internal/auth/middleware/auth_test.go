package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authsvc "github.com/manufacturing-erp/backend/internal/auth/service"
	usersmodel "github.com/manufacturing-erp/backend/internal/users/model"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/gin-gonic/gin"
)

type authenticationUserRepository struct {
	usersrepo.Repository
	user *usersmodel.User
	err  error
}

func (r authenticationUserRepository) FindByID(context.Context, primitive.ObjectID) (*usersmodel.User, error) {
	return r.user, r.err
}

func TestAuthenticateRequiresAnActiveUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := primitive.NewObjectID()
	tokens := authsvc.NewTokenManager("access-test-secret", "refresh-test-secret", time.Minute, time.Hour)
	accessToken, err := tokens.CreateAccessToken(userID, "test@example.test", nil, nil)
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}

	tests := []struct {
		name       string
		user       *usersmodel.User
		err        error
		statusCode int
	}{
		{name: "active user", user: &usersmodel.User{ID: userID, Status: "active"}, statusCode: http.StatusNoContent},
		{name: "inactive user", user: &usersmodel.User{ID: userID, Status: "inactive"}, statusCode: http.StatusUnauthorized},
		{name: "deleted user", err: mongo.ErrNoDocuments, statusCode: http.StatusUnauthorized},
		{name: "database failure", err: errors.New("database unavailable"), statusCode: http.StatusInternalServerError},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/protected", Authenticate(tokens, authenticationUserRepository{user: test.user, err: test.err}), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			request.Header.Set("Authorization", "Bearer "+accessToken)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.statusCode {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.statusCode, response.Body.String())
			}
		})
	}
}

var _ usersrepo.Repository = authenticationUserRepository{}
