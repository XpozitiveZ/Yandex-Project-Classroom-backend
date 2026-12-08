package repo

import (
	"os"
	"path/filepath"
	"testing"

	"Classroom/Runner/internal/domain"
)

func TestCheckpointPublication(t *testing.T) {
	root := t.TempDir()
	ref := domain.CheckpointRef{ID: "cloud-maker", Version: 1}
	dir := CheckpointDir(root, ref)
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		t.Fatal(err)
	}
	pending := makePendingCheckpoint(t, filepath.Dir(dir))
	if _, err := LoadCheckpoint(root, ref); err == nil {
		t.Fatal("an unpublished pair can be loaded")
	}
	manifest := CheckpointManifest{CheckpointRef: ref, Image: "ubuntu.img", Packages: []string{"make"}}
	if err := PublishCheckpoint(pending, dir, manifest); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadCheckpoint(root, ref); err != nil || got != dir {
		t.Fatalf("LoadCheckpoint = %q, %v; want %q", got, err, dir)
	}
	before, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	other := makePendingCheckpoint(t, filepath.Dir(dir))
	manifest.Image = "different.img"
	if err := PublishCheckpoint(other, dir, manifest); err == nil {
		t.Fatal("publishing replaced a ready version")
	}
	after, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil || string(before) != string(after) {
		t.Fatalf("ready manifest changed to %q, error %v", after, err)
	}
	if err := os.Remove(filepath.Join(dir, CheckerDiskName)); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCheckpoint(root, ref); err == nil {
		t.Fatal("a checkpoint missing the checker disk can be loaded")
	}
}

func makePendingCheckpoint(t *testing.T, parent string) string {
	t.Helper()
	dir, err := os.MkdirTemp(parent, ".pending-")
	if err != nil {
		t.Fatal(err)
	}
	for _, disk := range []string{BaseDiskName, WorkerDiskName, CheckerDiskName} {
		if err := os.WriteFile(filepath.Join(dir, disk), []byte("test disk"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
