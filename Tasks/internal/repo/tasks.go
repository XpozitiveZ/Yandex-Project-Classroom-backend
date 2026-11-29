package repo

import (
	"Classroom/Tasks/internal/domain"
	"Classroom/Tasks/internal/dto"
	"context"
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type taskRepo struct {
	storage *sqlx.DB
	qb      sq.StatementBuilderType
}

func NewTaskRepo(storage *sqlx.DB) *taskRepo {
	qb := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	return &taskRepo{
		storage: storage,
		qb:      qb,
	}
}

func (r *taskRepo) CourseExists(ctx context.Context, courseID string) (bool, error) {
	query, args := r.qb.
		Select("TRUE").
		From("courses").
		Where(sq.Eq{"course_id": courseID}).
		MustSql()
	var isExists bool
	err := r.storage.GetContext(ctx, &isExists, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isExists, nil
}

func (r *taskRepo) Create(ctx context.Context, payload dto.CreateTaskDTO) (domain.Task, error) {
	query, args := r.qb.
		Insert("tasks").
		Columns("course_id", "lesson_id", "title", "content").
		Values(payload.CourseID, payload.LessonID, payload.Title, payload.Content).
		Suffix("RETURNING *").
		MustSql()

	var task Task
	if err := r.storage.GetContext(ctx, &task, query, args...); err != nil {
		return domain.Task{}, err
	}

	return task.ToDomain(), nil
}

func (r *taskRepo) GetByID(ctx context.Context, id string) (domain.Task, error) {
	query, args := r.qb.
		Select("*").
		From("tasks").
		Where(sq.Eq{"task_id": id}).
		MustSql()

	var task Task
	err := r.storage.GetContext(ctx, &task, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Task{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Task{}, err
	}

	return task.ToDomain(), nil
}

// LessonCourseID возвращает course_id урока или domain.ErrLessonNotFound.
func (r *taskRepo) LessonCourseID(ctx context.Context, lessonID string) (string, error) {
	query, args := r.qb.
		Select("course_id").
		From("lessons").
		Where(sq.Eq{"lesson_id": lessonID}).
		MustSql()

	var courseID string
	err := r.storage.GetContext(ctx, &courseID, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrLessonNotFound
	}
	if err != nil {
		return "", err
	}
	return courseID, nil
}

func (r *taskRepo) ListByCourseID(ctx context.Context, courseID string, lessonID *string) ([]domain.Task, error) {
	b := r.qb.
		Select("*").
		From("tasks").
		Where(sq.Eq{"course_id": courseID}).
		OrderBy("created_at")
	if lessonID != nil {
		b = b.Where(sq.Eq{"lesson_id": *lessonID})
	}
	query, args := b.MustSql()

	var tasks []Task
	err := r.storage.SelectContext(ctx, &tasks, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return []domain.Task{}, nil
	}
	if err != nil {
		return nil, err
	}

	result := make([]domain.Task, len(tasks))
	for i, task := range tasks {
		result[i] = task.ToDomain()
	}

	return result, nil
}

func (r *taskRepo) Update(ctx context.Context, task domain.Task) error {
	query, args := r.qb.
		Update("tasks").
		Set("title", task.Title).
		Set("content", task.Content).
		Where(sq.Eq{"task_id": task.ID}).
		MustSql()

	_, err := r.storage.ExecContext(ctx, query, args...)
	return err
}

func (r *taskRepo) Delete(ctx context.Context, id string) error {
	query, args := r.qb.
		Delete("tasks").
		Where(sq.Eq{"task_id": id}).
		MustSql()

	res, err := r.storage.ExecContext(ctx, query, args...)
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (r *taskRepo) ListByStudentID(ctx context.Context, studentID, courseID string, lessonID *string) ([]domain.StudentTask, error) {
	b := r.qb.
		Select(
			"t.task_id AS task_id",
			"t.title AS title",
			"t.content AS content",
			"COALESCE(ts.completed, FALSE) AS completed",
			"t.created_at AS created_at",
			"e.course_id AS course_id",
			"t.lesson_id AS lesson_id",
		).
		From("tasks t").
		Join("enrollments e ON e.course_id = t.course_id").
		LeftJoin("task_submissions ts ON ts.task_id = t.task_id AND ts.student_id = e.student_id").
		Where(sq.Eq{"e.student_id": studentID, "t.course_id": courseID}).
		OrderBy("t.created_at")
	if lessonID != nil {
		b = b.Where(sq.Eq{"t.lesson_id": *lessonID})
	}
	query, args := b.MustSql()

	var tasks []StudentTask
	err := r.storage.SelectContext(ctx, &tasks, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return []domain.StudentTask{}, nil
	}
	if err != nil {
		return nil, err
	}

	result := make([]domain.StudentTask, len(tasks))
	for i, task := range tasks {
		result[i] = task.ToDomain()
	}

	return result, nil
}
