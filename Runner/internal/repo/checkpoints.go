package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"Classroom/Runner/internal/domain"
)

const (
	BaseDiskName    = "base.img"
	WorkerDiskName  = "worker.qcow2"
	CheckerDiskName = "checker.qcow2"
	managedMarker   = ".classroom-managed"
)

var taskIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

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
	if err := verifyManifest(dir, ref); err != nil {
		return "", err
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

func verifyManifest(dir string, ref domain.CheckpointRef) error {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return fmt.Errorf("checkpoint %s v%d is unavailable: %w", ref.ID, ref.Version, err)
	}
	var manifest CheckpointManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if manifest.CheckpointRef != ref {
		return errors.New("checkpoint manifest does not match the requested version")
	}
	return nil
}

func MarkManaged(dir string) error {
	f, err := os.OpenFile(filepath.Join(dir, managedMarker), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0444)
	if err != nil {
		return err
	}
	return f.Close()
}

// TaskCheckpoints returns published UUID-named checkpoints and whether they
// are known to have been managed by Classroom.
func TaskCheckpoints(root string) (map[domain.CheckpointRef]bool, error) {
	checkpoints := filepath.Join(root, "checkpoints")
	tasks, err := os.ReadDir(checkpoints)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	found := make(map[domain.CheckpointRef]bool)
	for _, task := range tasks {
		if !task.IsDir() || !taskIDPattern.MatchString(task.Name()) {
			continue
		}
		versions, err := os.ReadDir(filepath.Join(checkpoints, task.Name()))
		if err != nil {
			return nil, err
		}
		for _, version := range versions {
			number, err := strconv.ParseInt(strings.TrimPrefix(version.Name(), "v"), 10, 32)
			if err != nil || number <= 0 || !version.IsDir() || version.Name() != "v"+strconv.FormatInt(number, 10) {
				continue
			}
			ref := domain.CheckpointRef{ID: task.Name(), Version: int(number)}
			dir := CheckpointDir(root, ref)
			if verifyManifest(dir, ref) != nil {
				continue
			}
			info, err := os.Lstat(filepath.Join(dir, managedMarker))
			found[ref] = err == nil && info.Mode().IsRegular()
		}
	}
	return found, nil
}

func RemoveCheckpoint(root string, ref domain.CheckpointRef) error {
	if !ref.Valid() || !taskIDPattern.MatchString(ref.ID) {
		return errors.New("invalid classroom checkpoint reference")
	}
	dir := CheckpointDir(root, ref)
	if err := verifyManifest(dir, ref); err != nil {
		return err
	}
	// Keep the manifest until all large files are removed so a partial
	// cleanup can be retried on the next sweep.
	for _, name := range []string{CheckerDiskName, WorkerDiskName, BaseDiskName, "manifest.json", managedMarker} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(dir); err != nil {
		return err
	}
	_ = os.Remove(filepath.Dir(dir)) // Another version or preparation may still be present.
	return nil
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
