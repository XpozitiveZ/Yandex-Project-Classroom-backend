package domain

import "errors"

var (
	ErrNotFound = errors.New("not found")

	ErrInviteExpired      = errors.New("invite is expired or exhausted")
	ErrAlreadyMember      = errors.New("user is already a member of the course")
	ErrTeacherCannotLeave = errors.New("teacher cannot leave own course")
)

var (
	ErrCheckMember  = errors.New("failed to check member")
	ErrCheckTeacher = errors.New("failed to check teacher")
)
