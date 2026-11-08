package service

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	authdto "github.com/manufacturing-erp/backend/internal/auth/dto"
	authmodel "github.com/manufacturing-erp/backend/internal/auth/model"
	authrepo "github.com/manufacturing-erp/backend/internal/auth/repository"
	rolesmodel "github.com/manufacturing-erp/backend/internal/roles/model"
	rolesrepo "github.com/manufacturing-erp/backend/internal/roles/repository"
	rolesvc "github.com/manufacturing-erp/backend/internal/roles/service"
	usersmodel "github.com/manufacturing-erp/backend/internal/users/model"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
	usersvc "github.com/manufacturing-erp/backend/internal/users/service"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/security"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type refreshAuthRepository struct {
	authrepo.Repository
	token      *authmodel.RefreshToken
	consumeErr error
	stored     int
}

func (r *refreshAuthRepository) StoreRefreshToken(context.Context, authmodel.RefreshToken) error {
	r.stored++
	return nil
}

func (r *refreshAuthRepository) FindRefreshToken(context.Context, string) (*authmodel.RefreshToken, error) {
	return r.token, nil
}

func (r *refreshAuthRepository) ConsumeRefreshToken(context.Context, string) (*authmodel.RefreshToken, error) {
	if r.consumeErr != nil {
		return nil, r.consumeErr
	}
	if r.token == nil {
		return nil, mongo.ErrNoDocuments
	}
	return r.token, nil
}

func (r *refreshAuthRepository) RevokeRefreshToken(context.Context, string) error { return nil }
func (r *refreshAuthRepository) RevokeUserTokens(context.Context, primitive.ObjectID) error {
	return nil
}

type refreshUserRepository struct {
	usersrepo.Repository
	user *usersmodel.User
}

func (r refreshUserRepository) FindByID(context.Context, primitive.ObjectID) (*usersmodel.User, error) {
	if r.user == nil {
		return nil, mongo.ErrNoDocuments
	}
	return r.user, nil
}

type refreshRoleRepository struct{ rolesrepo.Repository }

func (refreshRoleRepository) FindByIDs(context.Context, []primitive.ObjectID) ([]rolesmodel.Role, error) {
	return nil, nil
}

func newRefreshService(user *usersmodel.User, repo *refreshAuthRepository) *Service {
	users := usersvc.New(refreshUserRepository{user: user}, security.NewPasswordHasher(4))
	roles := rolesvc.New(refreshRoleRepository{})
	tokens := NewTokenManager("access-test-secret", "refresh-test-secret", time.Minute, time.Hour)
	return New(repo, users, roles, tokens, nil)
}

func TestRefreshRejectsInactiveUsers(t *testing.T) {
	userID := primitive.NewObjectID()
	repo := &refreshAuthRepository{token: &authmodel.RefreshToken{UserID: userID}}
	svc := newRefreshService(&usersmodel.User{ID: userID, Status: "inactive"}, repo)

	_, err := svc.Refresh(context.Background(), authdto.RefreshRequest{RefreshToken: "opaque"}, "", "")
	if !stderrors.Is(err, apperrors.ErrUnauthorized) {
		t.Fatalf("expected inactive user's refresh to be unauthorized, got %v", err)
	}
	if repo.stored != 0 {
		t.Fatalf("inactive user's refresh issued %d replacement tokens", repo.stored)
	}
}

func TestRefreshPropagatesTokenStoreFailures(t *testing.T) {
	storeErr := stderrors.New("token store unavailable")
	repo := &refreshAuthRepository{consumeErr: storeErr}
	svc := newRefreshService(nil, repo)

	_, err := svc.Refresh(context.Background(), authdto.RefreshRequest{RefreshToken: "opaque"}, "", "")
	if !stderrors.Is(err, storeErr) {
		t.Fatalf("expected token store error to be propagated, got %v", err)
	}
	if repo.stored != 0 {
		t.Fatalf("failed refresh issued %d replacement tokens", repo.stored)
	}
}

func TestRefreshRejectsConsumedOrUnknownTokens(t *testing.T) {
	repo := &refreshAuthRepository{}
	svc := newRefreshService(nil, repo)

	_, err := svc.Refresh(context.Background(), authdto.RefreshRequest{RefreshToken: "opaque"}, "", "")
	if !stderrors.Is(err, apperrors.ErrUnauthorized) {
		t.Fatalf("expected unknown refresh token to be unauthorized, got %v", err)
	}
}

var _ usersrepo.Repository = refreshUserRepository{}
var _ rolesrepo.Repository = refreshRoleRepository{}
