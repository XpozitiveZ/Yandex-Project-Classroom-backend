package domain

import "time"

type Lesson struct {
	ID        string
	CourseID  string
	Title     string
	Content   string
	CreatedAt time.Time
}
