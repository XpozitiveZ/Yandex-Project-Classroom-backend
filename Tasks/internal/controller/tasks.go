package controller

import (
	"context"
	"errors"
	"log/slog"

	"Classroom/Tasks/internal/domain"
	"Classroom/Tasks/internal/dto"
	"Classroom/Tasks/internal/service"
	pb "Classroom/Tasks/pkg/api/tasks"

	"github.com/go-playground/validator/v10"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type TaskService interface {
	Create(ctx context.Context, dto dto.CreateTaskDTO) (string, error)
	Update(ctx context.Context, dto dto.UpdateTaskDTO) (domain.Task, error)
	Delete(ctx context.Context, id string) error
	GetTaskByID(ctx context.Context, id string) (domain.Task, error)
	ListByCourseID(ctx context.Context, courseID string, lessonID *string) ([]domain.Task, error)
	ListByStudentID(ctx context.Context, studentID, courseID string, lessonID *string) ([]domain.StudentTask, error)

	ListTaskStatuses(ctx context.Context, taskID string) ([]domain.TaskStatus, error)
	SetTaskStatus(ctx context.Context, taskID, userID string, completed bool) (domain.TaskStatus, error)
}

type taskController struct {
	svc      TaskService
	labs     *service.LabService
	logger   *slog.Logger
	validate *validator.Validate
	pb.UnimplementedTasksServiceServer
}

func NewTaskController(logger *slog.Logger, svc TaskService, labs *service.LabService) *taskController {
	validate := validator.New()
	return &taskController{
		svc:      svc,
		labs:     labs,
		logger:   logger,
		validate: validate,
	}
}

func (c *taskController) Init(srv *grpc.Server) {
	pb.RegisterTasksServiceServer(srv, c)
}

func (c *taskController) CreateTask(ctx context.Context, req *pb.CreateTaskRequest) (*pb.CreateTaskResponse, error) {
	dto := dto.CreateTaskDTO{
		Title:    req.Title,
		Content:  req.Description,
		CourseID: req.CourseId,
		LessonID: req.LessonId,
		Type:     req.TaskType,
		MaxScore: req.MaxScore,
	}

	if err := c.validate.Struct(dto); err != nil {
		c.logger.Debug("invalid request", "err", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}
	if req.Lab != nil {
		dto.Lab = labConfigFromProto(req.Lab)
		if err := c.labs.ValidateConfig(dto.Lab); err != nil {
			return nil, c.labError(err)
		}
	}

	taskID, err := c.svc.Create(ctx, dto)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "course not found")
	}
	if errors.Is(err, domain.ErrLessonNotFound) {
		return nil, status.Error(codes.NotFound, "lesson not found")
	}
	if errors.Is(err, domain.ErrLessonCourseMismatch) {
		return nil, status.Error(codes.InvalidArgument, "lesson does not belong to the course")
	}
	if errors.Is(err, domain.ErrInvalidInput) {
		return nil, status.Error(codes.InvalidArgument, "invalid task type, lab configuration, or maximum score")
	}
	if err != nil {
		c.logger.Error("failed to create task", "err", err)
		return nil, status.Error(codes.Internal, "failed to create task")
	}

	return &pb.CreateTaskResponse{TaskId: taskID}, nil
}

func (c *taskController) GetTask(ctx context.Context, req *pb.GetTaskRequest) (*pb.GetTaskResponse, error) {
	if err := c.validate.Var(req.TaskId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}

	task, err := c.svc.GetTaskByID(ctx, req.TaskId)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	if err != nil {
		c.logger.Error("failed to get task", "err", err, "id", req.TaskId)
		return nil, status.Error(codes.Internal, "failed to get task")
	}

	return &pb.GetTaskResponse{
		Task: &pb.Task{
			TaskId:    task.ID,
			Title:     task.Title,
			Content:   task.Content,
			CourseId:  task.CourseID,
			LessonId:  task.LessonID,
			CreatedAt: timestamppb.New(task.CreatedAt),
			TaskType:  task.Type,
			MaxScore:  task.MaxScore,
		},
	}, nil
}

func (c *taskController) GetTasks(ctx context.Context, req *pb.GetTasksRequest) (*pb.GetTasksResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}
	if req.LessonId != nil {
		if err := c.validate.Var(req.GetLessonId(), "uuid"); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid lesson id")
		}
	}
	tasks, err := c.svc.ListByCourseID(ctx, req.CourseId, req.LessonId)
	if err != nil {
		c.logger.Error("failed to get tasks", "err", err, "course_id", req.CourseId)
		return nil, status.Error(codes.Internal, "failed to get tasks")
	}

	pbTasks := make([]*pb.Task, len(tasks))
	for i, task := range tasks {
		pbTasks[i] = &pb.Task{
			TaskId:    task.ID,
			Title:     task.Title,
			Content:   task.Content,
			CourseId:  task.CourseID,
			LessonId:  task.LessonID,
			CreatedAt: timestamppb.New(task.CreatedAt),
			TaskType:  task.Type,
			MaxScore:  task.MaxScore,
		}
	}
	return &pb.GetTasksResponse{Tasks: pbTasks}, nil
}

func (c *taskController) UpdateTask(ctx context.Context, req *pb.UpdateTaskRequest) (*pb.UpdateTaskResponse, error) {
	dto := dto.UpdateTaskDTO{
		Title:    req.Title,
		Content:  req.Content,
		TaskID:   req.TaskId,
		MaxScore: req.MaxScore,
	}
	if err := c.validate.Struct(dto); err != nil {
		c.logger.Debug("invalid request", "err", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid request: %v", err)
	}

	task, err := c.svc.Update(ctx, dto)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	if errors.Is(err, domain.ErrInvalidInput) {
		return nil, status.Error(codes.InvalidArgument, "maximum score must be positive")
	}
	if errors.Is(err, domain.ErrConflict) {
		return nil, status.Error(codes.FailedPrecondition, "maximum score is below an existing grade")
	}
	if err != nil {
		c.logger.Error("failed to update task", "err", err, "id", req.TaskId)
		return nil, status.Error(codes.Internal, "failed to update task")
	}

	return &pb.UpdateTaskResponse{
		Task: &pb.Task{
			TaskId:    task.ID,
			Title:     task.Title,
			Content:   task.Content,
			CourseId:  task.CourseID,
			LessonId:  task.LessonID,
			CreatedAt: timestamppb.New(task.CreatedAt),
			TaskType:  task.Type,
			MaxScore:  task.MaxScore,
		},
	}, nil
}

func (c *taskController) ChangeStatusTask(ctx context.Context, req *pb.ChangeStatusTaskRequest) (*pb.ChangeStatusTaskResponse, error) {
	if err := c.validate.Var(req.TaskId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}
	if err := c.validate.Var(req.StudentId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid student id")
	}

	taskStatus, err := c.svc.SetTaskStatus(ctx, req.TaskId, req.StudentId, req.Completed)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	if errors.Is(err, domain.ErrConflict) {
		return nil, status.Error(codes.FailedPrecondition, "completion is managed by laboratory grading")
	}
	if err != nil {
		c.logger.Error("failed to update task status", "err", err, "task_id", req.TaskId, "student_id", req.StudentId)
		return nil, status.Error(codes.Internal, "failed to update task status")
	}

	return &pb.ChangeStatusTaskResponse{TaskStatus: taskStatus.Completed}, nil
}

func (c *taskController) DeleteTask(ctx context.Context, req *pb.DeleteTaskRequest) (*pb.DeleteTaskResponse, error) {
	if err := c.validate.Var(req.TaskId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}
	err := c.svc.Delete(ctx, req.TaskId)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	if err != nil {
		c.logger.Error("failed to delete task", "err", err, "id", req.TaskId)
		return nil, status.Error(codes.Internal, "failed to delete task")
	}
	return &pb.DeleteTaskResponse{Success: true}, nil
}

func (c *taskController) GetTasksForStudent(ctx context.Context, req *pb.GetTasksForStudentRequest) (*pb.GetTasksForStudentResponse, error) {
	if err := c.validate.Var(req.CourseId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid course id")
	}
	if err := c.validate.Var(req.StudentId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid student id")
	}

	if req.LessonId != nil {
		if err := c.validate.Var(req.GetLessonId(), "uuid"); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid lesson id")
		}
	}
	tasks, err := c.svc.ListByStudentID(ctx, req.StudentId, req.CourseId, req.LessonId)
	if err != nil {
		c.logger.Error("failed to get tasks for student", "err", err, "student_id", req.StudentId, "course_id", req.CourseId)
		return nil, status.Error(codes.Internal, "failed to get tasks for student")
	}

	pbTasks := make([]*pb.StudentTask, len(tasks))
	for i, task := range tasks {
		pbTasks[i] = &pb.StudentTask{
			TaskId:    task.ID,
			Title:     task.Title,
			Content:   task.Content,
			CourseId:  task.CourseID,
			Completed: task.Completed,
			LessonId:  task.LessonID,
			CreatedAt: timestamppb.New(task.CreatedAt),
			TaskType:  task.Type,
			MaxScore:  task.MaxScore,
			Score:     task.Score,
		}
	}
	return &pb.GetTasksForStudentResponse{Tasks: pbTasks}, nil

}

func (c *taskController) GetStudentStatuses(ctx context.Context, req *pb.GetStudentStatusesRequest) (*pb.GetStudentStatusesResponse, error) {
	if err := c.validate.Var(req.TaskId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}

	statuses, err := c.svc.ListTaskStatuses(ctx, req.TaskId)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	if err != nil {
		c.logger.Error("failed to get student statuses", "err", err, "task_id", req.TaskId)
		return nil, status.Error(codes.Internal, "failed to get student statuses")
	}

	pbStatuses := make([]*pb.TaskStatus, len(statuses))
	for i, status := range statuses {
		pbStatuses[i] = &pb.TaskStatus{
			StudentId: status.UserID,
			Completed: status.Completed,
			TaskId:    status.TaskID,
			MaxScore:  status.MaxScore,
			Score:     status.Score,
		}
	}

	return &pb.GetStudentStatusesResponse{Statuses: pbStatuses}, nil
}
