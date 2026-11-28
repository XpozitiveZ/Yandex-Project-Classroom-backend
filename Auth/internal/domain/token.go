package domain

import "time"

type RefreshToken struct {
	UserID    string
	ExpiresAt time.Time
}
