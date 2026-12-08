package controller

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
)

func TestReconcileCheckpoints(t *testing.T) {
	root := t.TempDir()
	const activeTask = "00000000-0000-4000-8000-000000000001"
	current := domain.CheckpointRef{ID: activeTask, Version: 3}
	pinned := domain.CheckpointRef{ID: activeTask, Version: 2}
	superseded := domain.CheckpointRef{ID: activeTask, Version: 1}
	orphan := domain.CheckpointRef{ID: "00000000-0000-4000-8000-000000000002", Version: 1}
	manual := domain.CheckpointRef{ID: "00000000-0000-4000-8000-000000000003", Version: 1}

	for _, ref := range []domain.CheckpointRef{current, pinned, superseded, orphan, manual} {
		dir := repo.CheckpointDir(root, ref)
		pending := filepath.Join(filepath.Dir(dir), ".pending-test")
		if err := os.MkdirAll(pending, 0755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{repo.BaseDiskName, repo.WorkerDiskName, repo.CheckerDiskName} {
			if err := os.WriteFile(filepath.Join(pending, name), nil, 0644); err != nil {
				t.Fatal(err)
			}
		}
		if ref == orphan {
			if err := repo.MarkManaged(pending); err != nil {
				t.Fatal(err)
			}
		}
		if err := repo.PublishCheckpoint(pending, dir, repo.CheckpointManifest{CheckpointRef: ref}); err != nil {
			t.Fatal(err)
		}
	}

	sweep := func(states, want map[domain.CheckpointRef]bool) {
		t.Helper()
		local, err := repo.TaskCheckpoints(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := reconcileCheckpoints(root, local, states, log.New(io.Discard, "", 0)); err != nil {
			t.Fatal(err)
		}
		got, err := repo.TaskCheckpoints(root)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("checkpoints after sweep = %+v, want %+v", got, want)
		}
	}
	sweep(map[domain.CheckpointRef]bool{current: true, pinned: true, superseded: false},
		map[domain.CheckpointRef]bool{current: true, pinned: true, manual: false})
	sweep(map[domain.CheckpointRef]bool{}, map[domain.CheckpointRef]bool{manual: false})
}
