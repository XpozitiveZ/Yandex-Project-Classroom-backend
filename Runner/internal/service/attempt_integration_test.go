//go:build integration

package service

import (
	"archive/tar"
	"context"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"Classroom/Runner/internal/domain"
	"Classroom/Runner/internal/repo"
)

func TestAttemptOnKVM(t *testing.T) {
	id := os.Getenv("RUNNER_TEST_CHECKPOINT")
	if id == "" {
		t.Skip("RUNNER_TEST_CHECKPOINT must name a prepared checkpoint at version 1")
	}
	ref := domain.CheckpointRef{ID: id, Version: 1}
	if !ref.Valid() {
		t.Fatal("invalid test checkpoint ID")
	}
	for _, tc := range []struct {
		name, recipe, reason string
		want                 domain.Verdict
		timeout              time.Duration
	}{
		{"isolated", `	! ip -4 route show default | grep -q '^default'
	python3 -c 'import socket; s = socket.socket(); s.settimeout(1); assert s.connect_ex(("192.168.243.1", 22)) != 0'
	nohup python3 -m http.server 8080 </dev/null >/tmp/runner-fixture.log 2>&1 &
`, "", domain.VerdictOK, 6 * time.Minute},
		{"start-error", "", "START_FAILED", domain.VerdictRE, 6 * time.Minute},
		{"timeout", "\tsleep 600\n", "TIME_LIMIT", domain.VerdictTL, 3 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), tc.timeout)
			defer cancel()
			var starting bool
			runner := New(log.New(os.Stderr, "runner: ", log.LstdFlags), func(event domain.Progress) {
				if event.Phase == "starting" {
					starting = true
				}
			})
			if tc.recipe != "" {
				runner.fetch = func(_ context.Context, dir, _, _ string) (repo.Snapshot, error) {
					return archiveFixture(dir, tc.recipe)
				}
			}
			result := runner.RunAttempt(ctx, domain.Attempt{
				CheckpointRef: ref,
				Repository:    "https://github.com/octocat/Hello-World",
				Network:       domain.NetworkIsolated,
				CheckScript:   []byte(probeScript),
			})
			t.Logf("result = %+v", result)
			if result.Verdict != tc.want || result.Reason != tc.reason || !starting {
				t.Fatalf("result = %+v; starting = %t; want %s %s after starting", result, starting, tc.want, tc.reason)
			}
			if tc.want == domain.VerdictOK && (result.Score == nil || *result.Score != 0 || result.MaxScore == nil || *result.MaxScore != 20) {
				t.Fatal("zero grade was not preserved")
			}
		})
	}
}

func archiveFixture(dir, recipe string) (repo.Snapshot, error) {
	snapshot := repo.Snapshot{Revision: "aabbccddaabbccddaabbccddaabbccddaabbccdd", Archive: filepath.Join(dir, "fixture.tar")}
	file, err := os.Create(snapshot.Archive)
	if err != nil {
		return snapshot, err
	}
	defer file.Close()
	archive := tar.NewWriter(file)
	for name, data := range map[string]string{"Makefile": "start:\n" + recipe, "probe": "isolated\n"} {
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(data))}); err != nil {
			return snapshot, err
		}
		if _, err := archive.Write([]byte(data)); err != nil {
			return snapshot, err
		}
	}
	return snapshot, archive.Close()
}

const probeScript = `import json, os, time
from urllib.error import URLError
from urllib.request import urlopen

while True:
    if os.path.isfile(os.environ["LAB_START_FILE"]):
        try:
            with urlopen(f"http://{os.environ['LAB_WORKER_HOST']}:8080/probe", timeout=2) as response:
                assert response.read() == b"isolated\n"
            break
        except (URLError, TimeoutError):
            pass
    time.sleep(1)
for event in ({"event": "ready"}, {"event": "test", "number": 1, "total": 1},
              {"event": "result", "score": 0, "max_score": 20}):
    print(json.dumps(event), flush=True)
`
