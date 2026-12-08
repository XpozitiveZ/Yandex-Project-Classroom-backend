package domain

import "errors"

// Общие ошибки домена
var (
	ErrNotFound             = errors.New("entity not found")
	ErrLessonNotFound       = errors.New("lesson not found")
	ErrLessonCourseMismatch = errors.New("lesson belongs to another course")
	ErrInvalidInput         = errors.New("invalid input")
	ErrAlreadyExists        = errors.New("entity already exists")
	ErrDatabase             = errors.New("database error")
	ErrConflict             = errors.New("operation conflicts with the current task state")
	ErrPermissionDenied     = errors.New("student is not enrolled in the course")
	ErrLeaseExpired         = errors.New("runner job lease is no longer active")
)
