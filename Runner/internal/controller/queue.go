package controller

import (
	"context"
	"errors"
	"log"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/service"
	pb "Classroom/Runner/pkg/api/runner"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const (
	pollInterval       = 2 * time.Second
	rpcTimeout         = 3 * time.Second
	renewInterval      = 10 * time.Second
	checkpointInterval = 30 * time.Second
	resultMessageLimit = 2048
)

func ServeQueue(ctx context.Context, socket string, logger *log.Logger) error {
	if !filepath.IsAbs(socket) {
		return errors.New("RUNNER_QUEUE_SOCKET must be an absolute path")
	}
	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	queue := pb.NewRunnerQueueClient(conn)
	var nextSweep time.Time
	for ctx.Err() == nil {
		call, cancel := context.WithTimeout(ctx, rpcTimeout)
		resp, err := queue.ClaimJob(call, &pb.ClaimJobRequest{})
		cancel()
		if err == nil && resp.Job != nil {
			processJob(ctx, queue, logger, resp.Job)
			nextSweep = time.Time{}
			continue
		}
		if err != nil && ctx.Err() == nil {
			logger.Printf("claim runner job: %v", err)
		}
		if !time.Now().Before(nextSweep) {
			sweepCheckpoints(ctx, queue, logger)
			nextSweep = time.Now().Add(checkpointInterval)
		}
		if !waitFor(ctx, pollInterval) {
			break
		}
	}
	return nil
}

func processJob(ctx context.Context, queue pb.RunnerQueueClient, logger *log.Logger, job *pb.RunnerJob) {
	leaseCtx, cancelLease := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelLease()
	go renewLease(leaseCtx, cancelLease, queue, logger, job.Lease)

	sweepCheckpoints(ctx, queue, logger)
	timeout := 25 * time.Minute
	if job.AttemptId != "" {
		timeout = time.Duration(job.TimeoutSeconds) * time.Second
	}
	run, cancel := context.WithTimeout(ctx, timeout)
	stopOnLostLease := context.AfterFunc(leaseCtx, cancel)
	defer stopOnLostLease()
	defer cancel()

	var progressMu sync.Mutex
	runner := service.New(logger, func(progress domain.Progress) {
		progressMu.Lock()
		defer progressMu.Unlock()
		if progress.TestNumber > math.MaxInt32 || progress.TestTotal > math.MaxInt32 {
			return
		}
		request := &pb.JobProgress{
			Lease: job.Lease, Phase: progress.Phase, ProvisioningStatus: progress.ProvisioningStatus,
			TestNumber: int32(progress.TestNumber), TestTotal: int32(progress.TestTotal),
		}
		err := sendUpdate(run, func(call context.Context) error {
			_, err := queue.ReportProgress(call, request)
			return err
		})
		if err != nil && run.Err() == nil {
			logger.Printf("report progress for job %s: %v", job.Lease.GetJobId(), err)
			if status.Code(err) == codes.FailedPrecondition {
				cancelLease()
			}
		}
	})
	logger.Printf("processing job %s for task %s version %d", job.Lease.GetJobId(), job.TaskId, job.CheckpointVersion)
	result := executeJob(run, runner, job)
	request := resultUpdate(job.Lease, result)

	finish, cancelFinish := context.WithTimeout(leaseCtx, 20*time.Second)
	defer cancelFinish()
	if err := sendUpdate(finish, func(call context.Context) error {
		_, err := queue.FinishJob(call, request)
		return err
	}); err != nil {
		logger.Printf("finish runner job %s: %v", job.Lease.GetJobId(), err)
	}
}

func renewLease(ctx context.Context, lost context.CancelFunc, queue pb.RunnerQueueClient, logger *log.Logger, lease *pb.JobLease) {
	lastRenewal := time.Now()
	for waitFor(ctx, renewInterval) {
		call, cancel := context.WithTimeout(ctx, rpcTimeout)
		_, err := queue.RenewJob(call, lease)
		cancel()
		if err == nil {
			lastRenewal = time.Now()
			continue
		}
		if status.Code(err) == codes.FailedPrecondition || time.Since(lastRenewal) >= 30*time.Second {
			logger.Printf("lost lease for runner job %s: %v", lease.GetJobId(), err)
			lost()
			return
		}
	}
}

func executeJob(ctx context.Context, runner *service.Runner, job *pb.RunnerJob) domain.Result {
	ref := domain.CheckpointRef{ID: job.TaskId, Version: int(job.CheckpointVersion)}
	if !ref.Valid() || !imageName(job.Image) || (job.WorkerImage != "" && !imageName(job.WorkerImage)) {
		return domain.Result{Verdict: domain.VerdictRE, Reason: "INFRA_ERROR", Message: "invalid Runner job configuration"}
	}
	if job.AttemptId == "" {
		return runner.PrepareForQueue(ctx, ref, filepath.Join(config.ImagesDir, job.Image), job.Packages, []byte(job.SetupScript))
	}
	if job.TimeoutSeconds <= 0 {
		return domain.Result{Verdict: domain.VerdictRE, Reason: "INFRA_ERROR", Message: "invalid attempt timeout"}
	}
	attempt := domain.Attempt{
		CheckpointRef: ref, Repository: job.RepositoryUrl, Revision: job.Revision,
		Network: domain.NetworkProfile(job.Network), CheckScript: []byte(job.CheckScript), Environment: []byte(job.EnvFile),
	}
	if job.WorkerImage != "" {
		attempt.WorkerImage = filepath.Join(config.ImagesDir, job.WorkerImage)
	}
	return runner.RunAttempt(ctx, attempt)
}

func resultUpdate(lease *pb.JobLease, result domain.Result) *pb.JobResult {
	update := &pb.JobResult{
		Lease: lease, Verdict: string(result.Verdict), Stage: result.Stage, Reason: result.Reason, Revision: result.Revision,
		Message: strings.ToValidUTF8(result.Message, ""),
	}
	if len(update.Message) > resultMessageLimit {
		const prefix = "...\n"
		tailStart := len(update.Message) - (resultMessageLimit - len(prefix))
		update.Message = prefix + strings.ToValidUTF8(update.Message[tailStart:], "")
	}
	if result.Score != nil && result.MaxScore != nil {
		if *result.MaxScore > math.MaxInt32 {
			update.Verdict = string(domain.VerdictRE)
			update.Reason = "CHECKER_ERROR"
			update.Message = "checker maximum exceeds the supported score range"
		} else {
			score, maxScore := int32(*result.Score), int32(*result.MaxScore)
			update.Score, update.MaxScore = &score, &maxScore
		}
	}
	return update
}

func sendUpdate(ctx context.Context, send func(context.Context) error) error {
	for ctx.Err() == nil {
		call, cancel := context.WithTimeout(ctx, rpcTimeout)
		err := send(call)
		cancel()
		switch status.Code(err) {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Internal:
			if waitFor(ctx, time.Second) {
				continue
			}
		}
		return err
	}
	return ctx.Err()
}

func waitFor(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
