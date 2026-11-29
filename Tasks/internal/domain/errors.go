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
)
