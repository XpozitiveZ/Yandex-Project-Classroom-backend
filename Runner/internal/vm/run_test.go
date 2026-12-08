package vm

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestStageImagePreservesLargerVirtualDisk(t *testing.T) {
	source := filepath.Join(t.TempDir(), "ubuntu.img")
	if err := os.WriteFile(source, nil, 0644); err != nil {
		t.Fatal(err)
	}
	const virtualSize = 20 << 30
	r := Run{libvirt: libvirt{command: func(_ context.Context, _ io.Reader, cmd string, args ...string) (string, error) {
		if cmd == "cp" {
			return "", os.WriteFile(args[len(args)-1], nil, 0644)
		}
		return fmt.Sprintf(`{"format":"qcow2","virtual-size":%d}`, virtualSize), nil
	}}}
	format, size, err := r.StageImage(context.Background(), filepath.Join(t.TempDir(), "base.img"), source)
	if err != nil || format != "qcow2" || size != virtualSize {
		t.Fatalf("StageImage = %q, %d, %v; want qcow2 disk of %d bytes", format, size, err, virtualSize)
	}
}
