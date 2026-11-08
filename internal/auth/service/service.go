package service

import (
	"context"
	"errors"
	"time"

	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	authdto "github.com/manufacturing-erp/backend/internal/auth/dto"
	authmodel "github.com/manufacturing-erp/backend/internal/auth/model"
	authrepo "github.com/manufacturing-erp/backend/internal/auth/repository"
	rolesvc "github.com/manufacturing-erp/backend/internal/roles/service"
	usersdto "github.com/manufacturing-erp/backend/internal/users/dto"
	usersmodel "github.com/manufacturing-erp/backend/internal/users/model"
	usersvc "github.com/manufacturing-erp/backend/internal/users/service"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Service struct {
	repo   authrepo.Repository
	users  *usersvc.Service
	roles  *rolesvc.Service
	tokens TokenManager
	audit  *auditsvc.Service
}

func New(repo authrepo.Repository, users *usersvc.Service, roles *rolesvc.Service, tokens TokenManager, audit *auditsvc.Service) *Service {
	return &Service{repo: repo, users: users, roles: roles, tokens: tokens, audit: audit}
}

func (s *Service) Register(ctx context.Context, req usersdto.RegisterRequest, deviceID, userAgent, ip string) (*authdto.AuthResponse, *usersmodel.User, error) {
	user, err := s.users.Register(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	response, err := s.issueTokens(ctx, user, deviceID, userAgent, ip)
	return response, user, err
}

func (s *Service) Login(ctx context.Context, req authdto.LoginRequest, userAgent, ip string) (*authdto.AuthResponse, *usersmodel.User, error) {
	user, err := s.users.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, nil, apperrors.ErrUnauthorized
	}
	if user.LockedUntil != nil && user.LockedUntil.After(time.Now().UTC()) {
		return nil, nil, apperrors.ErrForbidden
	}
	if user.Status != "active" || !s.users.ValidatePassword(user.PasswordHash, req.Password) {
		return nil, nil, apperrors.ErrUnauthorized
	}
	response, err := s.issueTokens(ctx, user, req.DeviceID, userAgent, ip)
	if err == nil {
		s.recordAudit(ctx, user.ID, "Login", user.ID.Hex(), nil, bson.M{"email": user.Email, "ip": ip})
	}
	return response, user, err
}

func (s *Service) Refresh(ctx context.Context, req authdto.RefreshRequest, userAgent, ip string) (*authdto.AuthResponse, error) {
	hash := s.tokens.HashRefreshToken(req.RefreshToken)
	stored, err := s.repo.ConsumeRefreshToken(ctx, hash)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, apperrors.ErrUnauthorized
		}
		return nil, err
	}
	user, err := s.users.FindByID(ctx, stored.UserID)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil, apperrors.ErrUnauthorized
		}
		return nil, err
	}
	if user.Status != "active" {
		return nil, apperrors.ErrUnauthorized
	}
	return s.issueTokens(ctx, user, req.DeviceID, userAgent, ip)
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return apperrors.ErrInvalidRequest
	}
	if err := s.repo.RevokeRefreshToken(ctx, s.tokens.HashRefreshToken(refreshToken)); err != nil {
		return err
	}
	s.recordAudit(ctx, primitive.NilObjectID, "Logout", "session", nil, bson.M{"refreshToken": "revoked"})
	return nil
}

func (s *Service) LogoutAll(ctx context.Context, userID primitive.ObjectID) error {
	if err := s.repo.RevokeUserTokens(ctx, userID); err != nil {
		return err
	}
	s.recordAudit(ctx, userID, "LogoutAll", userID.Hex(), nil, bson.M{"scope": "all"})
	return nil
}

func (s *Service) ChangePassword(ctx context.Context, userID primitive.ObjectID, req authdto.ChangePasswordRequest) error {
	if err := s.users.ChangePassword(ctx, userID, req.CurrentPassword, req.NewPassword); err != nil {
		return err
	}
	return s.repo.RevokeUserTokens(ctx, userID)
}

func (s *Service) ForgotPassword(context.Context, authdto.ForgotPasswordRequest) error { return nil }
func (s *Service) ResetPassword(context.Context, authdto.ResetPasswordRequest) error   { return nil }
func (s *Service) VerifyEmail(context.Context, authdto.VerifyEmailRequest) error       { return nil }

func (s *Service) issueTokens(ctx context.Context, user *usersmodel.User, deviceID, userAgent, ip string) (*authdto.AuthResponse, error) {
	roleNames, permissions, err := s.roles.ResolvePermissions(ctx, user.RoleIDs)
	if err != nil {
		return nil, err
	}
	accessToken, err := s.tokens.CreateAccessToken(user.ID, user.Email, roleNames, permissions)
	if err != nil {
		return nil, err
	}
	refreshToken, refreshHash, err := s.tokens.NewOpaqueRefreshToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if deviceID == "" {
		deviceID = "unknown"
	}
	if err := s.repo.StoreRefreshToken(ctx, authmodel.RefreshToken{ID: primitive.NewObjectID(), UserID: user.ID, TokenHash: refreshHash, DeviceID: deviceID, UserAgent: userAgent, IP: ip, ExpiresAt: now.Add(s.tokens.RefreshTTL()), CreatedAt: now}); err != nil {
		return nil, err
	}
	return &authdto.AuthResponse{AccessToken: accessToken, RefreshToken: refreshToken, TokenType: "Bearer", ExpiresIn: int64(s.tokens.AccessTTL().Seconds())}, nil
}

func (s *Service) recordAudit(ctx context.Context, actorID primitive.ObjectID, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil {
		return
	}
	var actor *primitive.ObjectID
	if !actorID.IsZero() {
		actor = &actorID
	}
	s.audit.Record(ctx, actor, action, "User", entityID, "", "", oldValue, newValue)
}
