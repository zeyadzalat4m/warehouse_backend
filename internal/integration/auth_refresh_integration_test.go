package integration

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	authsvc "github.com/manufacturing-erp/backend/internal/auth/service"
	usersdto "github.com/manufacturing-erp/backend/internal/users/dto"
	usersmodel "github.com/manufacturing-erp/backend/internal/users/model"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
	usersvc "github.com/manufacturing-erp/backend/internal/users/service"
	"github.com/manufacturing-erp/backend/pkg/security"
	"go.mongodb.org/mongo-driver/bson"
)

func TestIntegrationConcurrentRefreshConsumesTokenExactlyOnce(t *testing.T) {
	f := newFixture(t)
	api := newHTTPWorkflowClient(t, f)
	user := createAuthIntegrationUser(t, f, "concurrent-refresh@example.test")
	_, refreshToken := api.loginSession(t, user.Email, "integration-password")

	type result struct {
		status  int
		success bool
	}
	const requests = 2
	start := make(chan struct{})
	results := make(chan result, requests)
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			status, response := api.do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
				"refreshToken": refreshToken, "deviceId": "concurrent-refresh-test",
			}, nil)
			results <- result{status: status, success: response.Success}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var successful, consumed int
	for response := range results {
		if response.status == http.StatusOK && response.success {
			successful++
			continue
		}
		if response.status == http.StatusUnauthorized && !response.success {
			consumed++
			continue
		}
		t.Errorf("unexpected concurrent refresh result: status=%d success=%t", response.status, response.success)
	}
	if successful != 1 || consumed != 1 {
		t.Fatalf("simultaneous refresh requests: successful=%d consumed=%d, want exactly one each", successful, consumed)
	}
}

func TestIntegrationExpiredAccessAndInactiveOrDeletedUsersAreRejected(t *testing.T) {
	f := newFixture(t)
	api := newHTTPWorkflowClient(t, f)
	userRepository := usersrepo.NewMongoRepository(f.db)

	expiredUser := createAuthIntegrationUser(t, f, "expired-access@example.test")
	expiredTokens := authsvc.NewTokenManager(
		"integration-access-secret", "integration-refresh-secret", -time.Minute, time.Hour,
	)
	expiredAccessToken, err := expiredTokens.CreateAccessToken(expiredUser.ID, expiredUser.Email, nil, nil)
	if err != nil {
		t.Fatalf("create expired access token: %v", err)
	}
	api.requireStatus(t, http.StatusUnauthorized, http.MethodGet, "/api/v1/dashboard/stats", expiredAccessToken, nil, nil)

	inactiveUser := createAuthIntegrationUser(t, f, "inactive-user@example.test")
	inactiveAccessToken, inactiveRefreshToken := api.loginSession(t, inactiveUser.Email, "integration-password")
	if err := userRepository.Update(context.Background(), inactiveUser.ID, bson.M{"status": "inactive"}); err != nil {
		t.Fatalf("deactivate test user: %v", err)
	}
	api.requireStatus(t, http.StatusUnauthorized, http.MethodGet, "/api/v1/sales", inactiveAccessToken, nil, nil)
	api.requireStatus(t, http.StatusUnauthorized, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refreshToken": inactiveRefreshToken}, nil)

	deletedUser := createAuthIntegrationUser(t, f, "deleted-user@example.test")
	deletedAccessToken, deletedRefreshToken := api.loginSession(t, deletedUser.Email, "integration-password")
	if err := userRepository.SoftDelete(context.Background(), deletedUser.ID); err != nil {
		t.Fatalf("soft-delete test user: %v", err)
	}
	api.requireStatus(t, http.StatusUnauthorized, http.MethodGet, "/api/v1/sales", deletedAccessToken, nil, nil)
	api.requireStatus(t, http.StatusUnauthorized, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refreshToken": deletedRefreshToken}, nil)
}

func TestIntegrationExpiredAndUnknownRefreshTokensAreRejected(t *testing.T) {
	f := newFixture(t)
	api := newHTTPWorkflowClient(t, f)
	user := createAuthIntegrationUser(t, f, "refresh-expiry@example.test")
	_, expiredRefreshToken := api.loginSession(t, user.Email, "integration-password")

	tokens := authsvc.NewTokenManager(
		"integration-access-secret", "integration-refresh-secret", 15*time.Minute, time.Hour,
	)
	hash := tokens.HashRefreshToken(expiredRefreshToken)
	if _, err := f.db.Collection("refresh_tokens").UpdateOne(
		context.Background(),
		bson.M{"tokenHash": hash},
		bson.M{"$set": bson.M{"expiresAt": time.Now().UTC().Add(-time.Minute)}},
	); err != nil {
		t.Fatalf("expire isolated refresh token: %v", err)
	}
	api.requireStatus(t, http.StatusUnauthorized, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refreshToken": expiredRefreshToken,
	}, nil)
	api.requireStatus(t, http.StatusUnauthorized, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refreshToken": "unknown-refresh-token",
	}, nil)
}

func createAuthIntegrationUser(t *testing.T, f *fixture, email string) *usersmodel.User {
	t.Helper()
	user, err := usersvc.New(usersrepo.NewMongoRepository(f.db), security.NewPasswordHasher(4)).Register(
		context.Background(),
		usersdto.RegisterRequest{
			Email: email, Password: "integration-password",
			FirstName: "Integration", LastName: "Auth",
		},
	)
	if err != nil {
		t.Fatalf("create isolated auth test user: %v", err)
	}
	return user
}
