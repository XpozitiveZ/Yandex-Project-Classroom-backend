package controller

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"Classroom/Runner/internal/domain"
)

func TestPrepareReadsSetupFromStdin(t *testing.T) {
	var stdout, stderr bytes.Buffer
	runner := prepareRunnerStub{prepare: func(ref domain.CheckpointRef, setup []byte) domain.Result {
		if ref != (domain.CheckpointRef{ID: "cloud-maker", Version: 2}) || string(setup) != "echo ready\n" {
			t.Fatalf("Prepare received checkpoint %+v and script %q", ref, setup)
		}
		return domain.Result{Verdict: domain.VerdictOK}
	}}
	cli := New(runner, strings.NewReader("echo ready\r\n"), &stdout, &stderr)
	code := cli.Run(context.Background(), []string{"prepare", "-id", "cloud-maker", "-version", "2", "-setup-script", "-"})
	if code != 0 || stdout.String() != "{\"verdict\":\"OK\"}\n" || stderr.Len() != 0 {
		t.Fatalf("CLI returned %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}
}

type prepareRunnerStub struct {
	prepare func(domain.CheckpointRef, []byte) domain.Result
}

func (r prepareRunnerStub) Prepare(_ context.Context, ref domain.CheckpointRef, _ string, _ []string, setup []byte) domain.Result {
	return r.prepare(ref, setup)
}

func (prepareRunnerStub) Smoke(context.Context, domain.CheckpointRef, string, string) domain.Result {
	panic("unexpected Smoke call")
}

func (prepareRunnerStub) RunAttempt(context.Context, domain.Attempt) domain.Result {
	panic("unexpected RunAttempt call")
}

func TestCheckpointInput(t *testing.T) {
	for _, ref := range []domain.CheckpointRef{
		{ID: "../other", Version: 1}, {ID: "a/b", Version: 1}, {ID: "lab", Version: 0},
	} {
		if ref.Valid() {
			t.Errorf("unexpectedly valid checkpoint: %+v", ref)
		}
	}
	packages, err := parsePackages("git, qemu-utils:amd64, make")
	if err != nil || !reflect.DeepEqual(packages, []string{"git", "qemu-utils:amd64", "make"}) {
		t.Fatalf("parsePackages = %v, %v", packages, err)
	}
	for _, input := range []string{"-o", "git,", "git; id"} {
		if _, err := parsePackages(input); err == nil {
			t.Errorf("accepted invalid APT package list %q", input)
		}
	}
}
