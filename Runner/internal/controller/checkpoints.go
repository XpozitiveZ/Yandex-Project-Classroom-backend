package controller

import (
	"context"
	"errors"
	"fmt"
	"log"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
	"Classroom/Runner/internal/vm"
	pb "Classroom/Runner/pkg/api/runner"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func sweepCheckpoints(ctx context.Context, queue pb.RunnerQueueClient, logger *log.Logger) {
	if ctx.Err() != nil {
		return
	}
	err := vm.WithHostLock(func() error {
		local, err := repo.TaskCheckpoints(config.WorkDir)
		if err != nil || len(local) == 0 {
			return err
		}
		req := &pb.InspectCheckpointsRequest{}
		for ref := range local {
			req.Checkpoints = append(req.Checkpoints, &pb.CheckpointRef{TaskId: ref.ID, Version: int32(ref.Version)})
		}
		call, cancel := context.WithTimeout(ctx, rpcTimeout)
		resp, err := queue.InspectCheckpoints(call, req)
		cancel()
		if err != nil {
			return err
		}
		known := make(map[domain.CheckpointRef]bool, len(resp.GetCheckpoints()))
		for _, state := range resp.GetCheckpoints() {
			item := state.GetCheckpoint()
			ref := domain.CheckpointRef{ID: item.GetTaskId(), Version: int(item.GetVersion())}
			_, requested := local[ref]
			_, duplicate := known[ref]
			if !requested || duplicate {
				return errors.New("Tasks returned an unexpected checkpoint")
			}
			known[ref] = state.GetKeep()
		}
		call, cancel = context.WithTimeout(ctx, rpcTimeout)
		err = vm.RequireIdle(call)
		cancel()
		if err != nil {
			return err
		}
		return reconcileCheckpoints(config.WorkDir, local, known, logger)
	})
	if err != nil && ctx.Err() == nil && status.Code(err) != codes.Unimplemented {
		logger.Printf("clean up checkpoints: %v", err)
	}
}

func reconcileCheckpoints(root string, local, known map[domain.CheckpointRef]bool, logger *log.Logger) error {
	var failures []error
	for ref, managed := range local {
		keep, registered := known[ref]
		switch {
		case keep && !managed:
			// A checkpoint produced before cleanup was introduced can now be
			// associated with its Classroom version.
			if err := repo.MarkManaged(repo.CheckpointDir(root, ref)); err != nil {
				failures = append(failures, fmt.Errorf("mark %s v%d: %w", ref.ID, ref.Version, err))
			}
		case !keep && (managed || registered):
			if err := repo.RemoveCheckpoint(root, ref); err != nil {
				failures = append(failures, fmt.Errorf("remove %s v%d: %w", ref.ID, ref.Version, err))
			} else {
				logger.Printf("removed unused checkpoint %s v%d", ref.ID, ref.Version)
			}
		}
	}
	return errors.Join(failures...)
}
