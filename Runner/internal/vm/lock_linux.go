package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"Classroom/Runner/internal/config"
)

// WithHostLock prevents checkpoint cleanup and VM operations from overlapping,
// including when a CLI process and the queue service share the same workdir.
func WithHostLock(run func() error) error {
	if err := os.MkdirAll(config.WorkDir, 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(config.WorkDir, ".host.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock runner VM workspace: %w", err)
	}
	return run()
}
