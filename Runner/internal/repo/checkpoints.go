package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"Classroom/Runner/internal/domain"
)

const (
	BaseDiskName    = "base.img"
	WorkerDiskName  = "worker.qcow2"
	CheckerDiskName = "checker.qcow2"
)

type CheckpointManifest struct {
	domain.CheckpointRef
	Image    string   `json:"image"`
	Packages []string `json:"packages,omitempty"`
}

func CheckpointDir(root string, ref domain.CheckpointRef) string {
	return filepath.Join(root, "checkpoints", ref.ID, "v"+strconv.Itoa(ref.Version))
}

func LoadCheckpoint(root string, ref domain.CheckpointRef) (string, error) {
	dir := CheckpointDir(root, ref)
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return "", fmt.Errorf("checkpoint %s v%d is unavailable: %w", ref.ID, ref.Version, err)
	}
	var manifest CheckpointManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return "", err
	}
	if manifest.CheckpointRef != ref {
		return "", errors.New("checkpoint manifest does not match the requested version")
	}
	for _, name := range []string{BaseDiskName, WorkerDiskName, CheckerDiskName} {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("checkpoint %s is not a regular file", name)
		}
	}
	return dir, nil
}

func EnsureNewCheckpoint(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("checkpoint version already exists: %s", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func PublishCheckpoint(pending, dir string, manifest CheckpointManifest) error {
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pending, "manifest.json"), data, 0444); err != nil {
		return err
	}
	if err := EnsureNewCheckpoint(dir); err != nil {
		return err
	}
	// Publish the pair atomically on the same filesystem. A concurrent rename
	// cannot replace the nonempty directory of an already published version.
	return os.Rename(pending, dir)
}
