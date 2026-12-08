package vm

import (
	"context"
	"io"
	"reflect"
	"testing"
)

func TestLibvirtCleanupOnlyDestroysOwnedUUID(t *testing.T) {
	const owned = "d61dd01f-46a9-4bf8-bdcb-881e469d127f"
	const foreign = "5b507597-76a8-459d-b2a5-ea879343230e"
	for _, tc := range []struct {
		name, active string
		wantDestroy  bool
	}{
		{"owned domain is running", foreign + "\n" + owned + "\n", true},
		{"only foreign domain is running", foreign + "\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls [][]string
			v := libvirt{command: func(_ context.Context, _ io.Reader, cmd string, args ...string) (string, error) {
				calls = append(calls, append([]string{cmd}, args...))
				if args[2] == "list" {
					return tc.active, nil
				}
				return "", nil
			}}
			if err := v.remove(context.Background(), "domain", owned); err != nil {
				t.Fatal(err)
			}
			want := [][]string{{"virsh", "--connect", "qemu:///system", "list", "--uuid"}}
			if tc.wantDestroy {
				want = append(want, []string{"virsh", "--connect", "qemu:///system", "destroy", owned})
			}
			if !reflect.DeepEqual(calls, want) {
				t.Errorf("virsh calls = %v, want %v", calls, want)
			}
		})
	}
}
