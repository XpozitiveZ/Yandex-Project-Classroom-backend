package controller

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"Classroom/Tasks/internal/domain"
	pb "Classroom/Tasks/pkg/api/runner"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type RunnerQueue interface {
	Claim(context.Context) (*domain.LabJob, error)
	Renew(context.Context, domain.LabLease) error
	Progress(context.Context, domain.LabLease, domain.LabProgress) error
	Finish(context.Context, domain.LabLease, domain.LabResult) error
	CheckpointStates(context.Context, []domain.LabCheckpointRef) ([]domain.LabCheckpointState, error)
	Expire(context.Context) error
}

type queueController struct {
	pb.UnimplementedRunnerQueueServer
	queue  RunnerQueue
	logger *slog.Logger
}

func StartRunnerQueue(ctx context.Context, logger *slog.Logger, queue RunnerQueue, socket string) error {
	if !filepath.IsAbs(socket) {
		return errors.New("runner queue socket must use an absolute path")
	}
	if info, err := os.Lstat(socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("runner queue socket path is occupied")
		}
		conn, dialErr := net.DialTimeout("unix", socket, time.Second)
		if dialErr == nil {
			conn.Close()
			return errors.New("runner queue already has a listener")
		}
		if err := os.Remove(socket); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(socket, 0660); err != nil {
		listener.Close()
		return err
	}
	server := grpc.NewServer()
	pb.RegisterRunnerQueueServer(server, &queueController{queue: queue, logger: logger})
	context.AfterFunc(ctx, server.GracefulStop)
	go func() {
		if err := server.Serve(listener); err != nil && ctx.Err() == nil {
			logger.Error("runner queue listener stopped", "error", err)
		}
	}()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			sweep, cancel := context.WithTimeout(ctx, 3*time.Second)
			if err := queue.Expire(sweep); err != nil && ctx.Err() == nil {
				logger.Error("failed to expire runner leases", "error", err)
			}
			cancel()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return nil
}

func (c *queueController) ClaimJob(ctx context.Context, _ *pb.ClaimJobRequest) (*pb.ClaimJobResponse, error) {
	job, err := c.queue.Claim(ctx)
	if err != nil {
		return nil, c.rpcError(err)
	}
	if job == nil {
		return &pb.ClaimJobResponse{}, nil
	}
	return &pb.ClaimJobResponse{Job: &pb.RunnerJob{
		Lease:     &pb.JobLease{JobId: job.JobID, LeaseToken: job.Token},
		AttemptId: job.AttemptID, TaskId: job.TaskID, CheckpointVersion: job.Version,
		Image: job.Config.Image, Packages: job.Config.Packages,
		SetupScript: job.Config.SetupScript, CheckScript: job.Config.CheckScript,
		Network: job.Config.Network, WorkerImage: job.Config.WorkerImage, TimeoutSeconds: job.Config.TimeoutSeconds,
		RepositoryUrl: job.RepositoryURL, Revision: job.Revision, EnvFile: job.EnvFile,
	}}, nil
}

func (c *queueController) InspectCheckpoints(ctx context.Context, req *pb.InspectCheckpointsRequest) (*pb.InspectCheckpointsResponse, error) {
	refs := make([]domain.LabCheckpointRef, 0, len(req.GetCheckpoints()))
	for _, ref := range req.GetCheckpoints() {
		if uuid.Validate(ref.GetTaskId()) != nil || ref.GetVersion() <= 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid checkpoint reference")
		}
		refs = append(refs, domain.LabCheckpointRef{TaskID: ref.GetTaskId(), Version: ref.GetVersion()})
	}
	states, err := c.queue.CheckpointStates(ctx, refs)
	if err != nil {
		return nil, c.rpcError(err)
	}
	response := &pb.InspectCheckpointsResponse{}
	for _, state := range states {
		response.Checkpoints = append(response.Checkpoints, &pb.CheckpointState{
			Checkpoint: &pb.CheckpointRef{TaskId: state.TaskID, Version: state.Version},
			Keep:       state.Keep,
		})
	}
	return response, nil
}

func (c *queueController) RenewJob(ctx context.Context, req *pb.JobLease) (*pb.JobAcknowledgement, error) {
	lease, err := parseLease(req)
	if err != nil {
		return nil, err
	}
	return c.acknowledge(c.queue.Renew(ctx, lease))
}

func (c *queueController) ReportProgress(ctx context.Context, req *pb.JobProgress) (*pb.JobAcknowledgement, error) {
	lease, err := parseLease(req.Lease)
	if err != nil {
		return nil, err
	}
	switch req.Phase {
	case "":
		if req.ProvisioningStatus == "" {
			return nil, status.Error(codes.InvalidArgument, "missing provisioning status")
		}
	case "loading", "starting", "checking":
		if req.ProvisioningStatus != "" {
			return nil, status.Error(codes.InvalidArgument, "ambiguous progress")
		}
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid attempt phase")
	}
	if req.TestNumber < 0 || req.TestTotal < req.TestNumber ||
		(req.TestNumber == 0 && req.TestTotal != 0) || (req.TestNumber > 0 && req.Phase != "checking") {
		return nil, status.Error(codes.InvalidArgument, "invalid test progress")
	}
	return c.acknowledge(c.queue.Progress(ctx, lease, domain.LabProgress{
		ProvisioningStatus: req.ProvisioningStatus, Phase: req.Phase, TestNumber: req.TestNumber, TestTotal: req.TestTotal,
	}))
}

var runnerRevision = regexp.MustCompile(`^[a-f0-9]{40}$`)
var runnerReason = regexp.MustCompile(`^[A-Z_]{1,40}$`)
var runnerStage = regexp.MustCompile(`^[a-z_]{1,40}$`)

func (c *queueController) FinishJob(ctx context.Context, req *pb.JobResult) (*pb.JobAcknowledgement, error) {
	lease, err := parseLease(req.Lease)
	if err != nil {
		return nil, err
	}
	switch req.Verdict {
	case "OK":
		if (req.Score != nil || req.MaxScore != nil) &&
			(req.Score == nil || req.MaxScore == nil || *req.Score < 0 || *req.MaxScore <= 0 || *req.Score > *req.MaxScore) {
			return nil, status.Error(codes.InvalidArgument, "invalid checker score")
		}
	case "RE", "TL":
		if req.Score != nil || req.MaxScore != nil || !runnerReason.MatchString(req.Reason) {
			return nil, status.Error(codes.InvalidArgument, "invalid error result")
		}
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid verdict")
	}
	if req.Revision != "" && !runnerRevision.MatchString(req.Revision) {
		return nil, status.Error(codes.InvalidArgument, "invalid commit SHA")
	}
	if req.Stage != "" && !runnerStage.MatchString(req.Stage) {
		return nil, status.Error(codes.InvalidArgument, "invalid failure stage")
	}
	message := strings.ReplaceAll(req.Message, "\x00", "")
	if len(message) > 2048 {
		message = strings.ToValidUTF8(message[:2048], "")
	}
	return c.acknowledge(c.queue.Finish(ctx, lease, domain.LabResult{
		Verdict: req.Verdict, Stage: req.Stage, Reason: req.Reason, Message: message, Revision: req.Revision,
		Score: req.Score, MaxScore: req.MaxScore,
	}))
}

func parseLease(req *pb.JobLease) (domain.LabLease, error) {
	if req == nil {
		return domain.LabLease{}, status.Error(codes.InvalidArgument, "missing runner lease")
	}
	for _, value := range []string{req.JobId, req.LeaseToken} {
		if err := uuid.Validate(value); err != nil {
			return domain.LabLease{}, status.Error(codes.InvalidArgument, "invalid runner lease")
		}
	}
	return domain.LabLease{JobID: req.JobId, Token: req.LeaseToken}, nil
}

func (c *queueController) acknowledge(err error) (*pb.JobAcknowledgement, error) {
	if err != nil {
		return nil, c.rpcError(err)
	}
	return &pb.JobAcknowledgement{}, nil
}

func (c *queueController) rpcError(err error) error {
	switch {
	case errors.Is(err, domain.ErrLeaseExpired), errors.Is(err, domain.ErrNotFound):
		return status.Error(codes.FailedPrecondition, "runner job lease is no longer active")
	case errors.Is(err, domain.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, "invalid job update")
	default:
		c.logger.Error("runner queue operation failed", "error", err)
		return status.Error(codes.Internal, "runner queue operation failed")
	}
}
