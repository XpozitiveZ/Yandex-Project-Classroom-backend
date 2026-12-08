package service

import (
	"context"
	"errors"
	"log"

	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
	"Classroom/Runner/internal/vm"
)

type Runner struct {
	log     *log.Logger
	publish func(domain.Progress)
	fetch   func(context.Context, string, string, string) (repo.Snapshot, error)
}

func New(logger *log.Logger, publish func(domain.Progress)) *Runner {
	return &Runner{log: logger, publish: publish, fetch: repo.FetchGitHub}
}

type operation struct {
	*Runner
	stage string
}

func (r *Runner) Prepare(ctx context.Context, ref domain.CheckpointRef, image string, packages []string, setup []byte) domain.Result {
	return r.prepare(ctx, ref, image, packages, setup, false)
}

func (r *Runner) PrepareForQueue(ctx context.Context, ref domain.CheckpointRef, image string, packages []string, setup []byte) domain.Result {
	return r.prepare(ctx, ref, image, packages, setup, true)
}

func (r *Runner) prepare(ctx context.Context, ref domain.CheckpointRef, image string, packages []string, setup []byte, managed bool) domain.Result {
	op := operation{Runner: r, stage: "prepare"}
	err := vm.WithHostLock(func() error {
		return op.prepare(ctx, ref, image, packages, setup, managed)
	})
	return operationResult(err, op.stage)
}

func (r *Runner) Smoke(ctx context.Context, ref domain.CheckpointRef, image, expectCheckerFile string) domain.Result {
	op := operation{Runner: r, stage: "prepare"}
	err := vm.WithHostLock(func() error {
		return op.smoke(ctx, ref, image, expectCheckerFile)
	})
	return operationResult(err, op.stage)
}

func operationResult(err error, stage string) domain.Result {
	if err == nil {
		return domain.Result{Verdict: domain.VerdictOK}
	}
	out := domain.Result{Verdict: domain.VerdictRE, Stage: stage, Message: err.Error(), Reason: "INFRA_ERROR"}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		out.Verdict, out.Reason = domain.VerdictTL, "TIME_LIMIT"
	case errors.Is(err, context.Canceled):
		out.Reason = "INTERRUPTED"
	case stage == "check":
		out.Reason = "CHECK_FAILED"
	case stage == "setup":
		out.Reason = "SETUP_FAILED"
	case stage == "fetch":
		out.Reason = "FETCH_FAILED"
	case stage == "start":
		out.Reason = "START_FAILED"
	case stage == "checker":
		out.Reason = "CHECKER_ERROR"
	case stage == "cleanup":
		out.Reason = "CLEANUP_FAILED"
	}
	return out
}
