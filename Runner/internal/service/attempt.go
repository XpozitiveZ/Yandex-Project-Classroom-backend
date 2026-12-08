package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
	"Classroom/Runner/internal/vm"
)

const (
	solutionDir = "/home/runner/solution"
	checkerDir  = "/home/runner/.classroom-check"
	startMarker = checkerDir + "/start-ok"
)

func (r *Runner) RunAttempt(ctx context.Context, input domain.Attempt) domain.Result {
	op := operation{Runner: r, stage: "prepare"}
	var revision string
	var grade checkGrade
	err := vm.WithHostLock(func() error {
		var err error
		revision, grade, err = op.attempt(ctx, input)
		return err
	})
	result := operationResult(err, op.stage)
	result.Revision = revision
	if err == nil {
		result.Score, result.MaxScore = &grade.Score, &grade.MaxScore
	}
	return result
}

func (s *operation) attempt(ctx context.Context, input domain.Attempt) (revision string, grade checkGrade, err error) {
	checkpointDir, err := repo.LoadCheckpoint(config.WorkDir, input.CheckpointRef)
	if err != nil {
		return "", grade, err
	}
	internet := input.Network == domain.NetworkNAT
	pair, err := vm.OpenAttempt(ctx, s.log, internet)
	if err != nil {
		return "", grade, err
	}
	defer func() {
		if cleanupErr := pair.Close(); cleanupErr != nil {
			if err == nil {
				s.stage = "cleanup"
			}
			err = errors.Join(err, cleanupErr)
		}
	}()
	s.stage = "fetch"
	s.publish(domain.Progress{CheckpointRef: input.CheckpointRef, Phase: "loading"})
	snapshot, err := s.fetch(ctx, pair.Dir(), input.Repository, input.Revision)
	if err != nil {
		return snapshot.Revision, grade, err
	}
	revision = snapshot.Revision

	s.stage = "boot"
	worker, checker := vm.NewWorker(internet), vm.NewChecker(internet)
	if err := startAttemptVM(ctx, pair, &worker, checkpointDir, repo.WorkerDiskName); err != nil {
		return revision, grade, err
	}
	if err := startAttemptVM(ctx, pair, &checker, checkpointDir, repo.CheckerDiskName); err != nil {
		return revision, grade, err
	}
	if err := pair.Wait(ctx, checker); err != nil {
		return revision, grade, err
	}
	s.stage = "checker"
	if _, err := pair.Exec(ctx, checker, nil, "umask 077; mkdir -p "+checkerDir); err != nil {
		return revision, grade, err
	}
	grade, err = s.evaluate(ctx, pair, worker, checker, input, snapshot.Archive)
	return revision, grade, err
}

func startAttemptVM(ctx context.Context, pair *vm.Run, machine *vm.Machine, checkpointDir, diskName string) error {
	disk := filepath.Join(pair.Dir(), diskName)
	if err := pair.Overlay(ctx, disk, filepath.Join(checkpointDir, diskName), "qcow2"); err != nil {
		return err
	}
	return pair.Start(ctx, machine, disk, nil)
}

func (s *operation) evaluate(ctx context.Context, pair *vm.Run, worker, checker vm.Machine, input domain.Attempt, archive string) (checkGrade, error) {
	ctx, cancel := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	defer func() {
		cancel()
		jobs.Wait()
	}()
	var started atomic.Bool
	var workerStage atomic.Value
	workerStage.Store("boot")
	checkDone := make(chan checkOutcome, 1)
	jobs.Add(2)
	go func() {
		defer jobs.Done()
		grade, err := runChecker(ctx, pair, checker, input.CheckScript, started.Load, func(number, total int) {
			s.publish(domain.Progress{CheckpointRef: input.CheckpointRef, Phase: "checking", TestNumber: number, TestTotal: total})
		})
		checkDone <- checkOutcome{grade: grade, err: err}
	}()
	workerDone := make(chan error, 1)
	go func() {
		defer jobs.Done()
		workerDone <- s.startSolution(ctx, pair, worker, input, archive, func(stage string) { workerStage.Store(stage) })
	}()

	select {
	case err := <-workerDone:
		if err != nil {
			s.stage = workerStage.Load().(string)
			return checkGrade{}, err
		}
	case outcome := <-checkDone:
		if ctx.Err() != nil {
			s.stage = workerStage.Load().(string)
			return checkGrade{}, ctx.Err()
		}
		s.stage = "checker"
		return checkGrade{}, outcome.err
	case <-ctx.Done():
		s.stage = workerStage.Load().(string)
		return checkGrade{}, ctx.Err()
	}

	s.stage = "checker"
	s.publish(domain.Progress{CheckpointRef: input.CheckpointRef, Phase: "checking"})
	started.Store(true)
	if _, err := pair.Exec(ctx, checker, nil, "umask 077; touch "+startMarker); err != nil {
		return checkGrade{}, err
	}
	select {
	case outcome := <-checkDone:
		return outcome.grade, outcome.err
	case <-ctx.Done():
		return checkGrade{}, ctx.Err()
	}
}

func (s *operation) startSolution(ctx context.Context, pair *vm.Run, worker vm.Machine, input domain.Attempt, archive string, stage func(string)) error {
	if err := pair.Wait(ctx, worker); err != nil {
		return err
	}
	stage("transfer")
	if err := streamFile(ctx, pair, worker, archive, "mkdir -p "+solutionDir+
		" && tar --extract --directory="+solutionDir+" --no-same-owner --no-same-permissions -f -"); err != nil {
		return err
	}
	if input.Environment != nil {
		const env = "cd " + solutionDir + " && umask 077 && file=$(mktemp .env.XXXXXX) && cat > \"$file\" && mv -fT -- \"$file\" .env"
		if err := guestCommand(ctx, pair, worker, bytes.NewReader(input.Environment), env); err != nil {
			return err
		}
	}
	if input.WorkerImage != "" {
		const imageDir = "/var/lib/libvirt/images/clouds/images"
		dst := vm.QuoteArgument(imageDir + "/" + filepath.Base(input.WorkerImage))
		if err := streamFile(ctx, pair, worker, input.WorkerImage, "sudo -n install -d -m 0755 "+imageDir+
			" && sudo -n tee "+dst+" >/dev/null"); err != nil {
			return err
		}
	}
	stage("start")
	s.publish(domain.Progress{CheckpointRef: input.CheckpointRef, Phase: "starting"})
	return guestCommand(ctx, pair, worker, nil, "sudo -n -H -- make -C "+solutionDir+" start")
}

func streamFile(ctx context.Context, pair *vm.Run, machine vm.Machine, local, command string) error {
	file, err := os.Open(local)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s must be a regular file", local)
	}
	return guestCommand(ctx, pair, machine, file, command)
}

func guestCommand(ctx context.Context, pair *vm.Run, machine vm.Machine, stdin io.Reader, command string) error {
	var output logTail
	err := pair.Stream(ctx, machine, stdin, &output, &output, command)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

type logTail []byte

func (tail *logTail) Write(data []byte) (int, error) {
	const limit = 16 * 1024
	if len(data) >= limit {
		*tail = append((*tail)[:0], data[len(data)-limit:]...)
	} else {
		if overflow := len(*tail) + len(data) - limit; overflow > 0 {
			*tail = (*tail)[:copy(*tail, (*tail)[overflow:])]
		}
		*tail = append(*tail, data...)
	}
	return len(data), nil
}
