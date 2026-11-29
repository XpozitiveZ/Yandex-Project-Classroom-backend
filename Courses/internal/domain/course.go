package domain

import "time"

type Course struct {
	ID          string
	TeacherID   string
	Title       string
	Description string
	Visibility  bool
	Public      bool
	StartTime   *time.Time
	EndTime     *time.Time
	CreatedAt   time.Time
}

type PublicCourse struct {
	Course   Course
	IsMember bool
}
