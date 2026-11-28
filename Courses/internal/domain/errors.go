package domain

import "errors"

var (
	ErrNotFound = errors.New("not found")

	ErrCourseHidden     = errors.New("course is hidden")
	ErrCourseNotStarted = errors.New("course is not started yet")
	ErrCourseOver       = errors.New("course is over")
)

var (
	ErrCheckMember  = errors.New("failed to check member")
	ErrCheckTeacher = errors.New("failed to check teacher")
)
