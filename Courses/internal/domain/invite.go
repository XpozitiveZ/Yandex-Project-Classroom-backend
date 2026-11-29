package domain

import "time"

type CreateInviteParams struct {
	CourseID  string
	CreatedBy string
	Code      string
	ExpiresAt *time.Time
	MaxUses   *int32
}
