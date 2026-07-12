package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type TokenClaims struct {
	UserID      string   `json:"userId"`
	Email       string   `json:"email"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	accessSecret  []byte
	refreshSecret []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
}

func NewTokenManager(accessSecret, refreshSecret string, accessTTL, refreshTTL time.Duration) TokenManager {
	return TokenManager{accessSecret: []byte(accessSecret), refreshSecret: []byte(refreshSecret), accessTTL: accessTTL, refreshTTL: refreshTTL}
}

func (m TokenManager) AccessTTL() time.Duration {
	return m.accessTTL
}

func (m TokenManager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

func (m TokenManager) CreateAccessToken(userID primitive.ObjectID, email string, roles []string, permissions []string) (string, error) {
	now := time.Now().UTC()
	claims := TokenClaims{
		UserID:      userID.Hex(),
		Email:       email,
		Roles:       roles,
		Permissions: permissions,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.Hex(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.accessSecret)
}

func (m TokenManager) ParseAccessToken(token string) (*TokenClaims, error) {
	parsed, err := jwt.ParseWithClaims(token, &TokenClaims{}, func(*jwt.Token) (any, error) {
		return m.accessSecret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*TokenClaims)
	if !ok || !parsed.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}

func (m TokenManager) NewOpaqueRefreshToken() (string, string, error) {
	raw := make([]byte, 48)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token, m.refreshSecret), nil
}

func HashToken(token string, secret []byte) string {
	sum := sha256.Sum256(append([]byte(token), secret...))
	return hex.EncodeToString(sum[:])
}

func (m TokenManager) HashRefreshToken(token string) string {
	return HashToken(token, m.refreshSecret)
}
