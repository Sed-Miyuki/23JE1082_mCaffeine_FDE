package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pep-po-tool/internal/domain"
)

const defaultSessionTTL = 24 * time.Hour

type sessionPayload struct {
	UserID     string `json:"uid"`
	Username   string `json:"usr"`
	Email      string `json:"eml"`
	IsCreator  bool   `json:"crt"`
	IsApprover bool   `json:"apr"`
	ExpiresAt  int64  `json:"exp"`
}

// AuthService handles password hashing, credential verification, and signed session tokens.
type AuthService struct {
	users  UserRepository
	secret []byte
	ttl    time.Duration
}

// NewAuthService constructs an AuthService. If secret is empty (non-prod local dev), a random ephemeral secret is generated.
func NewAuthService(users UserRepository, secret string) (*AuthService, error) {
	var key []byte
	if strings.TrimSpace(secret) == "" {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("generate ephemeral auth secret: %w", err)
		}
	} else {
		key = []byte(secret)
	}

	return &AuthService{
		users:  users,
		secret: key,
		ttl:    defaultSessionTTL,
	}, nil
}

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// Authenticate verifies username/email + password and returns the authenticated user.
func (s *AuthService) Authenticate(ctx context.Context, login, password string) (*domain.User, error) {
	if strings.TrimSpace(login) == "" || password == "" {
		return nil, domain.ErrUnauthorized
	}

	user, err := s.users.FindByUsernameOrEmail(ctx, login)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, domain.ErrUnauthorized
	}
	return user, nil
}

// IssueSessionToken creates an HMAC-SHA256 signed session token for user.
func (s *AuthService) IssueSessionToken(user domain.AuthUser) (string, error) {
	payload := sessionPayload{
		UserID:     user.ID,
		Username:   user.Username,
		Email:      user.Email,
		IsCreator:  user.IsCreator,
		IsApprover: user.IsApprover,
		ExpiresAt:  time.Now().UTC().Add(s.ttl).Unix(),
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal session payload: %w", err)
	}

	encoded := base64.RawURLEncoding.EncodeToString(raw)
	sig := s.sign(encoded)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifySessionToken validates the token signature and expiration and returns the AuthUser.
func (s *AuthService) VerifySessionToken(token string) (domain.AuthUser, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	encodedPayload, encodedSig := parts[0], parts[1]
	sigBytes, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	expectedSig := s.sign(encodedPayload)
	if !hmac.Equal(sigBytes, expectedSig) {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	raw, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	if time.Now().UTC().Unix() > payload.ExpiresAt {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	return domain.AuthUser{
		ID:         payload.UserID,
		Username:   payload.Username,
		Email:      payload.Email,
		IsCreator:  payload.IsCreator,
		IsApprover: payload.IsApprover,
	}, nil
}

func (s *AuthService) sign(data string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}
