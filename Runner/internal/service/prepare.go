package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
	"Classroom/Runner/internal/vm"
)

func (s *operation) prepare(ctx context.Context, ref domain.CheckpointRef, image string, packages []string, setup []byte, managed bool) (err error) {
	s.progress(ref, "preparing")
	dir := repo.CheckpointDir(config.WorkDir, ref)
	if err := repo.EnsureNewCheckpoint(dir); err != nil {
		return err
	}
	r, err := vm.Open(ctx, s.log, "prepare")
	if err != nil {
		return err
	}
	var pending string
	defer func() {
		cleanupErr := r.Close()
		if cleanupErr == nil && pending != "" {
			cleanupErr = os.RemoveAll(pending)
		}
		if cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("unable to clean preparation of %s: %v", dir, cleanupErr))
		}
	}()
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	pending, err = os.MkdirTemp(parent, ".pending-")
	if err != nil {
		return err
	}
	if err := os.Chmod(pending, 0755); err != nil {
		return err
	}
	if managed {
		if err := repo.MarkManaged(pending); err != nil {
			return err
		}
	}
	format, diskSize, err := r.StageImage(ctx, filepath.Join(pending, repo.BaseDiskName), image)
	if err != nil {
		return err
	}
	// Relative backing paths keep the chain valid after publication moves it.
	workerPath := filepath.Join(pending, repo.WorkerDiskName)
	if err := r.Overlay(ctx, workerPath, repo.BaseDiskName, format, diskSize); err != nil {
		return err
	}
	worker := vm.NewWorker(true)
	if err := r.Start(ctx, &worker, workerPath, nil); err != nil {
		return err
	}
	if err := r.Wait(ctx, worker); err != nil {
		return err
	}
	s.stage = "provision"
	s.log.Print("updating and installing packages inside worker")
	if err := r.InstallWorker(ctx, worker, append([]string{"--upgrade"}, packages...)...); err != nil {
		return err
	}
	if err := r.FreezeDisk(ctx, worker, workerPath); err != nil {
		return err
	}
	s.progress(ref, "worker_ready")

	checkerPath := filepath.Join(pending, repo.CheckerDiskName)
	if err := r.Overlay(ctx, checkerPath, repo.WorkerDiskName, "qcow2"); err != nil {
		return err
	}
	checker := vm.NewChecker(true)
	if err := r.Start(ctx, &checker, checkerPath, nil); err != nil {
		return err
	}
	if err := r.Wait(ctx, checker); err != nil {
		return err
	}
	if len(setup) != 0 {
		s.stage = "setup"
		s.log.Print("running setup.sh inside checker")
		if out, err := r.Exec(ctx, checker, bytes.NewReader(setup), "sudo -n /bin/bash -s --"); err != nil {
			return err
		} else if out != "" {
			s.log.Print(out)
		}
	}
	s.stage = "checkpoint"
	if err := r.FreezeDisk(ctx, checker, checkerPath); err != nil {
		return err
	}
	s.progress(ref, "checker_ready")

	s.stage = "cleanup"
	if err := r.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.stage = "publish"
	manifest := repo.CheckpointManifest{CheckpointRef: ref, Image: filepath.Base(image), Packages: packages}
	if err := repo.PublishCheckpoint(pending, dir, manifest); err != nil {
		return err
	}
	pending = ""
	s.progress(ref, "ready")
	return nil
}

func (s *operation) progress(ref domain.CheckpointRef, state string) {
	s.publish(domain.Progress{CheckpointRef: ref, ProvisioningStatus: state})
}
