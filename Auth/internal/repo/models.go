package repo

import (
	"Classroom/Auth/internal/domain"
	"time"
)

type User struct {
	ID           string `db:"user_id"`
	Email        string `db:"email"`
	PasswordHash []byte `db:"password_hash"`
	IsSuperUser  bool   `db:"is_superuser"`
	Role         string `db:"role"`
	FirstName    string `db:"first_name"`
	LastName     string `db:"last_name"`
}

func (u User) ToDomain() domain.User {
	return domain.User{
		ID:           u.ID,
		Email:        u.Email,
		PasswordHash: u.PasswordHash,
		IsSuperUser:  u.Role == domain.RoleSuperUser,
		Role:         u.Role,
		FirstName:    u.FirstName,
		LastName:     u.LastName,
	}
}

type RefreshToken struct {
	UserID    string `json:"user_id"`
	ExpiresAt int64  `json:"expires_at"`
}

func (r RefreshToken) ToDomain() domain.RefreshToken {
	return domain.RefreshToken{
		UserID:    r.UserID,
		ExpiresAt: time.Unix(r.ExpiresAt, 0),
	}
}
