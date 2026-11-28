package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pep-po-tool/internal/domain"
)

const (
	defaultAccessTTL  = 15 * time.Minute
	defaultRefreshTTL = 7 * 24 * time.Hour
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type accessJWTClaims struct {
	Sub        string `json:"sub"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	IsCreator  bool   `json:"is_creator"`
	IsApprover bool   `json:"is_approver"`
	Typ        string `json:"typ"`
	JTI        string `json:"jti"`
	Iat        int64  `json:"iat"`
	Exp        int64  `json:"exp"`
}

// TokenPair is returned upon successful login or refresh.
type TokenPair struct {
	User         domain.AuthUser `json:"user"`
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
}

// AuthService handles bcrypt auth, short-lived HS256 Access JWTs, and DB-backed Refresh Token rotation/revocation.
type AuthService struct {
	users         UserRepository
	refreshTokens RefreshTokenRepository
	tx            TxRunner
	secret        []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	nowFn         func() time.Time
}

// NewAuthService constructs an AuthService. If secret is empty (local dev), an ephemeral 32-byte key is generated.
func NewAuthService(users UserRepository, refreshTokens RefreshTokenRepository, tx TxRunner, secret string) (*AuthService, error) {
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
		users:         users,
		refreshTokens: refreshTokens,
		tx:            tx,
		secret:        key,
		accessTTL:     defaultAccessTTL,
		refreshTTL:    defaultRefreshTTL,
		nowFn:         func() time.Time { return time.Now().UTC() },
	}, nil
}

// AccessTTL returns the configured access JWT lifetime.
func (s *AuthService) AccessTTL() time.Duration { return s.accessTTL }

// RefreshTTL returns the configured refresh token lifetime.
func (s *AuthService) RefreshTTL() time.Duration { return s.refreshTTL }

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// Login verifies credentials and issues a short-lived Access JWT plus a DB-stored Refresh Token.
func (s *AuthService) Login(ctx context.Context, login, password string) (*TokenPair, error) {
	user, err := s.authenticate(ctx, login, password)
	if err != nil {
		return nil, err
	}

	authUser := user.ToAuthUser()
	accessJWT, err := s.IssueAccessToken(authUser)
	if err != nil {
		return nil, err
	}

	rawRefresh, refreshHash, err := generateOpaqueToken()
	if err != nil {
		return nil, err
	}

	err = s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		_, err := repos.RefreshTokens.Create(txCtx, domain.RefreshToken{
			UserID:    user.ID,
			TokenHash: refreshHash,
			ExpiresAt: s.nowFn().Add(s.refreshTTL),
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		User:         authUser,
		AccessToken:  accessJWT,
		RefreshToken: rawRefresh,
	}, nil
}

// Refresh validates and rotates a DB-backed refresh token, revoking all user sessions if token reuse is detected.
func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (*TokenPair, error) {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return nil, domain.ErrUnauthorized
	}

	tokenHash := hashToken(trimmed)
	var pair *TokenPair
	var unauthorized bool

	err := s.tx.RunInTx(ctx, func(txCtx context.Context, repos TxRepos) error {
		existing, err := repos.RefreshTokens.GetByHashForUpdate(txCtx, tokenHash)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				unauthorized = true
				return nil
			}
			return err
		}

		// Reuse detection: a previously rotated or revoked token was replayed.
		// Revoke every active refresh token for this user and commit the lockdown.
		if existing.RevokedAt != nil {
			if revErr := repos.RefreshTokens.RevokeAllForUser(txCtx, existing.UserID); revErr != nil {
				return revErr
			}
			unauthorized = true
			return nil
		}

		if s.nowFn().After(existing.ExpiresAt) {
			if revErr := repos.RefreshTokens.Revoke(txCtx, existing.ID, nil); revErr != nil {
				return revErr
			}
			unauthorized = true
			return nil
		}

		user, err := repos.Users.FindByID(txCtx, existing.UserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				unauthorized = true
				return nil
			}
			return err
		}

		authUser := user.ToAuthUser()
		accessJWT, err := s.IssueAccessToken(authUser)
		if err != nil {
			return err
		}

		newRawRefresh, newHash, err := generateOpaqueToken()
		if err != nil {
			return err
		}

		newRecord, err := repos.RefreshTokens.Create(txCtx, domain.RefreshToken{
			UserID:    user.ID,
			TokenHash: newHash,
			ExpiresAt: s.nowFn().Add(s.refreshTTL),
		})
		if err != nil {
			return err
		}

		if err := repos.RefreshTokens.Revoke(txCtx, existing.ID, &newRecord.ID); err != nil {
			return err
		}

		pair = &TokenPair{
			User:         authUser,
			AccessToken:  accessJWT,
			RefreshToken: newRawRefresh,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if unauthorized || pair == nil {
		return nil, domain.ErrUnauthorized
	}
	return pair, nil
}

// Logout revokes a single refresh token in the database.
func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return nil
	}
	return s.refreshTokens.RevokeByHash(ctx, hashToken(trimmed))
}

// LogoutAll revokes all active refresh tokens for userID.
func (s *AuthService) LogoutAll(ctx context.Context, userID string) error {
	return s.refreshTokens.RevokeAllForUser(ctx, userID)
}

// IssueAccessToken creates a standard 3-part HS256 RFC 7519 JWT for user.
func (s *AuthService) IssueAccessToken(user domain.AuthUser) (string, error) {
	now := s.nowFn()
	jti, _, err := generateOpaqueToken()
	if err != nil {
		return "", err
	}

	hdrBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", fmt.Errorf("marshal jwt header: %w", err)
	}

	claimsBytes, err := json.Marshal(accessJWTClaims{
		Sub:        user.ID,
		Username:   user.Username,
		Email:      user.Email,
		IsCreator:  user.IsCreator,
		IsApprover: user.IsApprover,
		Typ:        "access",
		JTI:        jti[:16],
		Iat:        now.Unix(),
		Exp:        now.Add(s.accessTTL).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("marshal jwt claims: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(claimsBytes)
	sig := s.sign(signingInput)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyAccessToken validates a 3-part HS256 JWT (rejecting alg:none or tampered signatures) and returns AuthUser.
func (s *AuthService) VerifyAccessToken(token string) (domain.AuthUser, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	hdrRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrRaw, &hdr); err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}
	if hdr.Alg != "HS256" || (hdr.Typ != "" && !strings.EqualFold(hdr.Typ, "JWT")) {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}
	signingInput := parts[0] + "." + parts[1]
	if !hmac.Equal(sigBytes, s.sign(signingInput)) {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	claimsRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}
	var claims accessJWTClaims
	if err := json.Unmarshal(claimsRaw, &claims); err != nil {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}
	if claims.Typ != "access" || claims.Sub == "" || s.nowFn().Unix() > claims.Exp {
		return domain.AuthUser{}, domain.ErrUnauthorized
	}

	return domain.AuthUser{
		ID:         claims.Sub,
		Username:   claims.Username,
		Email:      claims.Email,
		IsCreator:  claims.IsCreator,
		IsApprover: claims.IsApprover,
	}, nil
}

func (s *AuthService) authenticate(ctx context.Context, login, password string) (*domain.User, error) {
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

func (s *AuthService) sign(data string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func generateOpaqueToken() (raw string, shaHex string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate random token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
