package domain

import "time"

// User represents an application user with role capabilities.
type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	IsCreator    bool      `json:"is_creator"`
	IsApprover   bool      `json:"is_approver"`
	CreatedAt    time.Time `json:"created_at"`
}

// AuthUser represents the authenticated principal attached to request context.
type AuthUser struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	IsCreator  bool   `json:"is_creator"`
	IsApprover bool   `json:"is_approver"`
}

// ToAuthUser converts a User record into a safe AuthUser view.
func (u User) ToAuthUser() AuthUser {
	return AuthUser{
		ID:         u.ID,
		Username:   u.Username,
		Email:      u.Email,
		IsCreator:  u.IsCreator,
		IsApprover: u.IsApprover,
	}
}
