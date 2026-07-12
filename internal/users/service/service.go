package service

import (
	"context"
	"strings"

	"github.com/manufacturing-erp/backend/internal/users/dto"
	"github.com/manufacturing-erp/backend/internal/users/model"
	"github.com/manufacturing-erp/backend/internal/users/repository"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/security"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Service struct {
	repo   repository.Repository
	hasher security.PasswordHasher
}

func New(repo repository.Repository, hasher security.PasswordHasher) *Service {
	return &Service{repo: repo, hasher: hasher}
}

func (s *Service) Register(ctx context.Context, req dto.RegisterRequest) (*model.User, error) {
	hash, err := s.hasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		Email:        strings.ToLower(strings.TrimSpace(req.Email)),
		PasswordHash: hash,
		FirstName:    strings.TrimSpace(req.FirstName),
		LastName:     strings.TrimSpace(req.LastName),
		Status:       "active",
		RoleIDs:      []primitive.ObjectID{},
	}
	if err := s.repo.Create(ctx, user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	return user, nil
}

func (s *Service) Create(ctx context.Context, req dto.CreateUserRequest) (*model.User, error) {
	register := dto.RegisterRequest{Email: req.Email, Password: req.Password, FirstName: req.FirstName, LastName: req.LastName}
	user, err := s.Register(ctx, register)
	if err != nil {
		return nil, err
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	patch := bson.M{"department": req.Department, "branch": req.Branch, "status": status, "roleIds": req.RoleIDs}
	if err := s.repo.Update(ctx, user.ID, patch); err != nil {
		return nil, err
	}
	user.Department = req.Department
	user.Branch = req.Branch
	user.Status = status
	user.RoleIDs = req.RoleIDs
	return user, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.User, error) {
	user, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return user, err
}

func (s *Service) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	user, err := s.repo.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return user, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]model.User, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateUserRequest) error {
	patch := bson.M{}
	if req.FirstName != "" {
		patch["firstName"] = strings.TrimSpace(req.FirstName)
	}
	if req.LastName != "" {
		patch["lastName"] = strings.TrimSpace(req.LastName)
	}
	if req.Department != "" {
		patch["department"] = strings.TrimSpace(req.Department)
	}
	if req.Branch != "" {
		patch["branch"] = strings.TrimSpace(req.Branch)
	}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if req.RoleIDs != nil {
		patch["roleIds"] = req.RoleIDs
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	return s.repo.Update(ctx, id, patch)
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID) error {
	return s.repo.SoftDelete(ctx, id)
}

func (s *Service) ValidatePassword(hash, password string) bool {
	return s.hasher.Compare(hash, password)
}

func (s *Service) ChangePassword(ctx context.Context, userID primitive.ObjectID, currentPassword, newPassword string) error {
	user, err := s.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if !s.hasher.Compare(user.PasswordHash, currentPassword) {
		return apperrors.ErrUnauthorized
	}
	hash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	return s.repo.Update(ctx, userID, bson.M{"passwordHash": hash})
}
