package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
	"Classroom/Runner/internal/vm"
)

func (s *operation) smoke(ctx context.Context, ref domain.CheckpointRef, image, expectCheckerFile string) (err error) {
	var checkpointDir string
	if ref.Valid() {
		checkpointDir, err = repo.LoadCheckpoint(config.WorkDir, ref)
		if err != nil {
			return err
		}
	}
	r, err := vm.Open(ctx, s.log, "smoke")
	if err != nil {
		return err
	}
	defer func() {
		if cleanupErr := r.Close(); cleanupErr != nil {
			if err == nil {
				s.stage = "cleanup"
			}
			err = errors.Join(err, cleanupErr)
		}
	}()
	s.log.Printf("preparing temporary disks in %s", r.Dir())
	if err := smokeDisks(ctx, r, image, checkpointDir); err != nil {
		return err
	}
	boot, err := os.ReadFile(config.BootFile)
	if err != nil {
		return err
	}
	worker, checker := vm.NewWorker(true), vm.NewChecker(false)
	s.stage = "boot"
	if err := r.Start(ctx, &worker, filepath.Join(r.Dir(), repo.WorkerDiskName), boot); err != nil {
		return err
	}
	if err := r.Start(ctx, &checker, filepath.Join(r.Dir(), repo.CheckerDiskName), nil); err != nil {
		return err
	}
	for _, machine := range []vm.Machine{worker, checker} {
		if err := r.Wait(ctx, machine); err != nil {
			return err
		}
	}

	s.stage = "provision"
	if checkpointDir == "" {
		s.log.Print("installing Docker, libvirt and QEMU inside worker")
		if err := r.InstallWorker(ctx, worker); err != nil {
			return err
		}
	}
	if _, err := r.Exec(ctx, worker, nil, "sudo -n /usr/local/bin/runner-smoke-fixture"); err != nil {
		return err
	}
	if err := r.DisconnectBootstrap(ctx, worker); err != nil {
		return err
	}

	s.stage = "check"
	if checkpointDir != "" {
		for _, machine := range []vm.Machine{worker, checker} {
			const probe = "test ! -e /var/lib/classroom-runner-smoke-attempt && touch /var/lib/classroom-runner-smoke-attempt"
			if _, err := r.Exec(ctx, machine, nil, "sudo -n /bin/sh -ec "+vm.QuoteArgument(probe)); err != nil {
				return err
			}
		}
		s.log.Print("both guests started without the prior attempt's disk probe")
	}
	if expectCheckerFile != "" {
		path := vm.QuoteArgument(expectCheckerFile)
		if _, err := r.Exec(ctx, worker, nil, "sudo -n /usr/bin/test ! -e "+path); err != nil {
			return err
		}
		if _, err := r.Exec(ctx, checker, nil, "sudo -n /usr/bin/test -f "+path); err != nil {
			return err
		}
		s.log.Print("the setup.sh file exists only in checker")
	}
	s.log.Print("booting the nested guest through libvirt from a container inside worker")
	if out, err := r.Exec(ctx, worker, nil, "sudo -n /usr/local/bin/runner-check"); err != nil {
		return err
	} else {
		s.log.Print(out)
	}
	if _, err := r.Exec(ctx, checker, nil, `python3 -c 'from urllib.request import urlopen; assert urlopen("http://worker:8080/probe", timeout=5).read() == b"classroom-runner-smoke\n"'`); err != nil {
		return err
	}
	if err := r.RequireActive(ctx, worker, checker); err != nil {
		return err
	}
	s.log.Print("checker reached worker by name and both outer VMs are active")
	return nil
}

func smokeDisks(ctx context.Context, r *vm.Run, image, checkpointDir string) error {
	disks := []string{repo.WorkerDiskName, repo.CheckerDiskName}
	if checkpointDir == "" {
		format, diskSize, err := r.StageImage(ctx, filepath.Join(r.Dir(), repo.BaseDiskName), image)
		if err != nil {
			return err
		}
		for _, name := range disks {
			if err := r.Overlay(ctx, filepath.Join(r.Dir(), name), repo.BaseDiskName, format, diskSize); err != nil {
				return err
			}
		}
		return nil
	}
	for _, name := range disks {
		if err := r.Overlay(ctx, filepath.Join(r.Dir(), name), filepath.Join(checkpointDir, name), "qcow2"); err != nil {
			return err
		}
	}
	return nil
}
