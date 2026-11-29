package domain

import "time"

type Task struct {
	ID        string
	CourseID  string
	LessonID  string
	Title     string
	Content   string
	CreatedAt time.Time
}

type StudentTask struct {
	ID        string
	CourseID  string
	LessonID  string
	Title     string
	Content   string
	Completed bool
	CreatedAt time.Time
}

type TaskStatus struct {
	UserID    string
	TaskID    string
	Completed bool
}
