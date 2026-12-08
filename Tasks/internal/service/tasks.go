package service

import (
	"Classroom/Tasks/internal/domain"
	"Classroom/Tasks/internal/dto"
	"Classroom/Tasks/pkg/events"
	"context"
	"errors"
	"fmt"
	"log/slog"
)

type TaskRepo interface {
	Create(ctx context.Context, payload dto.CreateTaskDTO) (domain.Task, error)
	GetByID(ctx context.Context, id string) (domain.Task, error)
	ListByCourseID(ctx context.Context, courseID string, lessonID *string) ([]domain.Task, error)
	ListByStudentID(ctx context.Context, studentID, courseID string, lessonID *string) ([]domain.StudentTask, error)
	LessonCourseID(ctx context.Context, lessonID string) (string, error)
	Update(ctx context.Context, task domain.Task) error
	Delete(ctx context.Context, id string) error
	CourseExists(ctx context.Context, courseID string) (bool, error)
}

type StatusRepo interface {
	Create(ctx context.Context, status domain.TaskStatus) error
	Update(ctx context.Context, status domain.TaskStatus) error
	Get(ctx context.Context, taskID, userID string) (domain.TaskStatus, error)
	ListByTaskID(ctx context.Context, taskID string) ([]domain.TaskStatus, error)
}

type Producer interface {
	PublishTaskCreated(msg events.TaskCreated) error
}

type taskService struct {
	logger   *slog.Logger
	tasks    TaskRepo
	statuses StatusRepo
	producer Producer
}

func NewTaskService(logger *slog.Logger, tasks TaskRepo, statuses StatusRepo, producer Producer) *taskService {
	return &taskService{logger: logger, tasks: tasks, statuses: statuses, producer: producer}
}

func (s *taskService) Create(ctx context.Context, payload dto.CreateTaskDTO) (string, error) {
	switch payload.Type {
	case "", domain.TaskCheckbox:
		if payload.Lab != nil {
			return "", domain.ErrInvalidInput
		}
	case domain.TaskLab:
		if payload.Lab == nil || payload.MaxScore == nil {
			return "", domain.ErrInvalidInput
		}
	default:
		return "", domain.ErrInvalidInput
	}
	if payload.MaxScore != nil && *payload.MaxScore < 1 {
		return "", domain.ErrInvalidInput
	}

	courseExists, err := s.tasks.CourseExists(ctx, payload.CourseID)
	if err != nil {
		return "", fmt.Errorf("failed to check course exists: %w", err)
	}
	if !courseExists {
		return "", domain.ErrNotFound
	}

	lessonCourseID, err := s.tasks.LessonCourseID(ctx, payload.LessonID)
	if err != nil {
		if errors.Is(err, domain.ErrLessonNotFound) {
			return "", err
		}
		return "", fmt.Errorf("failed to check lesson: %w", err)
	}
	if lessonCourseID != payload.CourseID {
		return "", domain.ErrLessonCourseMismatch
	}

	task, err := s.tasks.Create(ctx, payload)
	if err != nil {
		return "", fmt.Errorf("failed to create task: %w", err)
	}

	msg := events.TaskCreated{
		TaskID:   task.ID,
		CourseID: task.CourseID,
	}
	if err = s.producer.PublishTaskCreated(msg); err != nil {
		s.logger.Error("failed to publish task created event", "err", err)
	}

	s.logger.Info("task created", "id", task.ID, "title", task.Title)
	return task.ID, nil
}

func (s *taskService) GetTaskByID(ctx context.Context, id string) (domain.Task, error) {
	return s.tasks.GetByID(ctx, id)
}

func (s *taskService) ListByCourseID(ctx context.Context, courseID string, lessonID *string) ([]domain.Task, error) {
	return s.tasks.ListByCourseID(ctx, courseID, lessonID)
}

func (s *taskService) Update(ctx context.Context, dto dto.UpdateTaskDTO) (domain.Task, error) {
	task, err := s.tasks.GetByID(ctx, dto.TaskID)
	if err != nil {
		return domain.Task{}, fmt.Errorf("failed to get task: %w", err)
	}

	if dto.Title != nil {
		task.Title = *dto.Title
	}
	if dto.Content != nil {
		task.Content = *dto.Content
	}

	if dto.MaxScore != nil && *dto.MaxScore < 1 {
		return domain.Task{}, domain.ErrInvalidInput
	}
	update := task
	update.MaxScore = dto.MaxScore
	if err = s.tasks.Update(ctx, update); err != nil {
		return domain.Task{}, fmt.Errorf("failed to update task: %w", err)
	}
	if dto.MaxScore != nil {
		task.MaxScore = dto.MaxScore
	}

	s.logger.Info("task updated", "id", task.ID, "title", task.Title, "content", task.Content)
	return task, nil
}

func (s *taskService) Delete(ctx context.Context, id string) error {
	return s.tasks.Delete(ctx, id)
}

func (s *taskService) SetTaskStatus(ctx context.Context, taskID, userID string, completed bool) (domain.TaskStatus, error) {
	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return domain.TaskStatus{}, fmt.Errorf("failed to get task: %w", err)
	}
	if task.Type == domain.TaskLab {
		return domain.TaskStatus{}, domain.ErrConflict
	}

	currentStatus, err := s.statuses.Get(ctx, task.ID, userID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.TaskStatus{}, fmt.Errorf("failed to get task status: %w", err)
	}

	if errors.Is(err, domain.ErrNotFound) {
		currentStatus = domain.TaskStatus{
			UserID:    userID,
			TaskID:    task.ID,
			Completed: completed,
		}
		if err := s.statuses.Create(ctx, currentStatus); err != nil {
			return domain.TaskStatus{}, fmt.Errorf("failed to create task status: %w", err)
		}

		s.logger.Info("task status created", "task_id", task.ID, "user_id", userID, "status", currentStatus.Completed)
		return currentStatus, nil
	}

	if currentStatus.Completed == completed {
		return currentStatus, nil
	}
	currentStatus.Completed = completed
	if err := s.statuses.Update(ctx, currentStatus); err != nil {
		return domain.TaskStatus{}, fmt.Errorf("failed to update task status: %w", err)
	}

	s.logger.Info("task status updated", "task_id", taskID, "user_id", userID, "status", currentStatus.Completed)
	return currentStatus, nil
}

func (s *taskService) ListTaskStatuses(ctx context.Context, taskID string) ([]domain.TaskStatus, error) {
	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to get task: %w", err)
	}

	return s.statuses.ListByTaskID(ctx, task.ID)
}

func (s *taskService) ListByStudentID(ctx context.Context, studentID, courseID string, lessonID *string) ([]domain.StudentTask, error) {

	return s.tasks.ListByStudentID(ctx, studentID, courseID, lessonID)
}
