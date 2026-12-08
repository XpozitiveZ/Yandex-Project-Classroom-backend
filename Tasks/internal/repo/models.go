package repo

import (
	"Classroom/Tasks/internal/domain"
	"time"
)

type StudentTask struct {
	ID        string    `db:"task_id"`
	CourseID  string    `db:"course_id"`
	LessonID  string    `db:"lesson_id"`
	Title     string    `db:"title"`
	Content   string    `db:"content"`
	Completed bool      `db:"completed"`
	CreatedAt time.Time `db:"created_at"`
	Type      string    `db:"task_type"`
	MaxScore  *int32    `db:"max_score"`
	Score     *int32    `db:"score"`
}

func (t StudentTask) ToDomain() domain.StudentTask {
	return domain.StudentTask{
		ID:        t.ID,
		CourseID:  t.CourseID,
		LessonID:  t.LessonID,
		Title:     t.Title,
		Content:   t.Content,
		Completed: t.Completed,
		CreatedAt: t.CreatedAt,
		Type:      t.Type,
		MaxScore:  t.MaxScore,
		Score:     t.Score,
	}
}

type Task struct {
	ID        string    `db:"task_id"`
	CourseID  string    `db:"course_id"`
	LessonID  string    `db:"lesson_id"`
	Title     string    `db:"title"`
	Content   string    `db:"content"`
	CreatedAt time.Time `db:"created_at"`
	Type      string    `db:"task_type"`
	MaxScore  *int32    `db:"max_score"`
}

func (t Task) ToDomain() domain.Task {
	return domain.Task{
		ID:        t.ID,
		CourseID:  t.CourseID,
		LessonID:  t.LessonID,
		Title:     t.Title,
		Content:   t.Content,
		CreatedAt: t.CreatedAt,
		Type:      t.Type,
		MaxScore:  t.MaxScore,
	}
}

type TaskStatus struct {
	UserID    string `db:"student_id"`
	TaskID    string `db:"task_id"`
	Completed bool   `db:"completed"`
	MaxScore  *int32 `db:"max_score"`
	Score     *int32 `db:"score"`
}

func (t TaskStatus) ToDomain() domain.TaskStatus {
	return domain.TaskStatus{
		UserID:    t.UserID,
		TaskID:    t.TaskID,
		Completed: t.Completed,
		MaxScore:  t.MaxScore,
		Score:     t.Score,
	}
}
