package service

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestTokenManagerCreatesAndParsesAccessToken(t *testing.T) {
	manager := NewTokenManager("access-secret", "refresh-secret", time.Minute, time.Hour)
	userID := primitive.NewObjectID()

	token, err := manager.CreateAccessToken(userID, "admin@example.com", []string{"Admin"}, []string{"User.View"})
	if err != nil {
		t.Fatalf("CreateAccessToken returned error: %v", err)
	}

	claims, err := manager.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("ParseAccessToken returned error: %v", err)
	}
	if claims.UserID != userID.Hex() {
		t.Fatalf("expected user id %s, got %s", userID.Hex(), claims.UserID)
	}
	if len(claims.Permissions) != 1 || claims.Permissions[0] != "User.View" {
		t.Fatalf("unexpected permissions: %#v", claims.Permissions)
	}
}

func TestRefreshTokenHashIsStable(t *testing.T) {
	manager := NewTokenManager("access-secret", "refresh-secret", time.Minute, time.Hour)
	first := manager.HashRefreshToken("token")
	second := manager.HashRefreshToken("token")
	if first == "" || first != second {
		t.Fatalf("expected stable non-empty hash")
	}
}
