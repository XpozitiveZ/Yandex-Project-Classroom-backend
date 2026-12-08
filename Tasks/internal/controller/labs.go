package controller

import (
	"context"
	"errors"
	"strings"

	"Classroom/Tasks/internal/domain"
	pb "Classroom/Tasks/pkg/api/tasks"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func labConfigFromProto(config *pb.LabConfig) *domain.LabConfig {
	timeout := int32(900)
	if config.TimeoutSeconds != nil {
		timeout = *config.TimeoutSeconds
	}
	return &domain.LabConfig{
		Template: config.Template, Image: config.Image, Network: config.Network,
		Packages: config.Packages, WorkerImage: config.WorkerImage, TimeoutSeconds: timeout,
		SetupScript: strings.ReplaceAll(config.SetupScript, "\r\n", "\n"),
		CheckScript: strings.ReplaceAll(config.CheckScript, "\r\n", "\n"),
	}
}

func (c *taskController) GetLab(ctx context.Context, req *pb.GetLabRequest) (*pb.LabDetails, error) {
	if err := c.validate.Var(req.TaskId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}
	lab, err := c.labs.Get(ctx, req.TaskId, req.IncludeTeacherFields)
	if err != nil {
		return nil, c.labError(err)
	}
	config := lab.Config
	return &pb.LabDetails{
		TaskId: lab.TaskID, CheckpointVersion: lab.Version, MaxScore: lab.MaxScore,
		ProvisioningStatus: lab.ProvisioningStatus, ProvisioningMessage: lab.ProvisioningMessage,
		ProvisioningStage: lab.ProvisioningStage, ProvisioningReason: lab.ProvisioningReason,
		Lab: &pb.LabConfig{
			Template: config.Template, Image: config.Image, Network: config.Network, Packages: config.Packages,
			SetupScript: config.SetupScript, CheckScript: config.CheckScript, WorkerImage: config.WorkerImage,
			TimeoutSeconds: &config.TimeoutSeconds,
		},
	}, nil
}

func (c *taskController) ListLabTemplates(_ context.Context, _ *pb.ListLabTemplatesRequest) (*pb.ListLabTemplatesResponse, error) {
	images, err := c.labs.Images()
	if err != nil {
		return nil, c.labError(err)
	}
	return &pb.ListLabTemplatesResponse{Templates: []*pb.LabTemplate{
		{Id: domain.VMTemplate, Title: "Virtual Machines", Images: images},
	}}, nil
}

func (c *taskController) ResetLabCheckpoint(ctx context.Context, req *pb.LabTaskRequest) (*pb.ResetLabCheckpointResponse, error) {
	if err := c.validate.Var(req.TaskId, "required,uuid"); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task id")
	}
	version, err := c.labs.Reset(ctx, req.TaskId)
	if err != nil {
		return nil, c.labError(err)
	}
	return &pb.ResetLabCheckpointResponse{CheckpointVersion: version, ProvisioningStatus: "not_prepared"}, nil
}

func (c *taskController) SubmitLab(ctx context.Context, req *pb.SubmitLabRequest) (*pb.LabAttempt, error) {
	if c.validate.Var(req.TaskId, "required,uuid") != nil || c.validate.Var(req.StudentId, "required,uuid") != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task or student id")
	}
	attempt, err := c.labs.Submit(ctx, domain.LabSubmission{
		TaskID: req.TaskId, StudentID: req.StudentId, RepositoryURL: req.RepositoryUrl,
		Revision: req.Revision, EnvFile: strings.ReplaceAll(req.EnvFile, "\r\n", "\n"),
	})
	if err != nil {
		return nil, c.labError(err)
	}
	return labAttemptToProto(attempt), nil
}

func (c *taskController) ListLabAttempts(ctx context.Context, req *pb.ListLabAttemptsRequest) (*pb.ListLabAttemptsResponse, error) {
	if c.validate.Var(req.TaskId, "required,uuid") != nil ||
		(req.StudentId != nil && c.validate.Var(*req.StudentId, "required,uuid") != nil) {
		return nil, status.Error(codes.InvalidArgument, "invalid task or student id")
	}
	attempts, err := c.labs.ListAttempts(ctx, req.TaskId, req.StudentId)
	if err != nil {
		return nil, c.labError(err)
	}
	response := &pb.ListLabAttemptsResponse{Attempts: make([]*pb.LabAttempt, 0, len(attempts))}
	for _, attempt := range attempts {
		response.Attempts = append(response.Attempts, labAttemptToProto(attempt))
	}
	return response, nil
}

func (c *taskController) GradeTask(ctx context.Context, req *pb.GradeTaskRequest) (*pb.TaskStatus, error) {
	if c.validate.Var(req.TaskId, "required,uuid") != nil || c.validate.Var(req.StudentId, "required,uuid") != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task or student id")
	}
	grade, err := c.labs.Grade(ctx, domain.TaskStatus{
		TaskID: req.TaskId, UserID: req.StudentId, Completed: req.Completed, Score: &req.Score,
	})
	if err != nil {
		return nil, c.labError(err)
	}
	return &pb.TaskStatus{
		TaskId: grade.TaskID, StudentId: grade.UserID, Completed: grade.Completed,
		Score: grade.Score, MaxScore: grade.MaxScore,
	}, nil
}

func labAttemptToProto(attempt domain.LabAttempt) *pb.LabAttempt {
	return &pb.LabAttempt{
		AttemptId: attempt.ID, TaskId: attempt.TaskID, StudentId: attempt.StudentID,
		CheckpointVersion: attempt.CheckpointVersion, RepositoryUrl: attempt.RepositoryURL,
		Revision: attempt.Revision, Status: attempt.Status, Phase: attempt.Phase,
		TestNumber: attempt.TestNumber, TestTotal: attempt.TestTotal, Verdict: attempt.Verdict,
		Reason: attempt.Reason, Message: attempt.Message, Score: attempt.Score,
		MaxScore: attempt.MaxScore, SubmittedAt: timestamppb.New(attempt.SubmittedAt),
	}
}

func (c *taskController) labError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		return status.Error(codes.NotFound, "task or student not found")
	case errors.Is(err, domain.ErrPermissionDenied):
		return status.Error(codes.PermissionDenied, "student is not enrolled")
	case errors.Is(err, domain.ErrConflict):
		return status.Error(codes.FailedPrecondition, "operation conflicts with the current task state")
	default:
		c.logger.Error("laboratory operation failed", "err", err)
		return status.Error(codes.Internal, "laboratory operation failed")
	}
}
