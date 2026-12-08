package domain

import "time"

type Task struct {
	ID        string
	CourseID  string
	LessonID  string
	Title     string
	Content   string
	CreatedAt time.Time
	Type      string
	MaxScore  *int32
}

type StudentTask struct {
	ID        string
	CourseID  string
	LessonID  string
	Title     string
	Content   string
	Completed bool
	CreatedAt time.Time
	Type      string
	MaxScore  *int32
	Score     *int32
}

type TaskStatus struct {
	UserID    string
	TaskID    string
	Completed bool
	MaxScore  *int32
	Score     *int32
}
