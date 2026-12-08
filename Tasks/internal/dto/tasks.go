package dto

import "Classroom/Tasks/internal/domain"

type CreateTaskDTO struct {
	Title    string `validate:"required"`
	Content  string `validate:"required"`
	CourseID string `validate:"required,uuid"`
	LessonID string `validate:"required,uuid"`
	Type     string
	MaxScore *int32
	Lab      *domain.LabConfig
}

type UpdateTaskDTO struct {
	TaskID   string `validate:"required,uuid"`
	Title    *string
	Content  *string
	MaxScore *int32
}
