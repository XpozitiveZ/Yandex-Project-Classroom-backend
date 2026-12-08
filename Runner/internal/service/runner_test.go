package service

import (
	"context"
	"errors"
	"testing"

	"Classroom/Runner/internal/domain"
)

func TestOperationResult(t *testing.T) {
	cases := []struct {
		err           error
		stage, reason string
		verdict       domain.Verdict
	}{
		{nil, "check", "", domain.VerdictOK},
		{errors.New("failure"), "check", "CHECK_FAILED", domain.VerdictRE},
		{errors.New("setup exited unsuccessfully"), "setup", "SETUP_FAILED", domain.VerdictRE},
		{context.DeadlineExceeded, "setup", "TIME_LIMIT", domain.VerdictTL},
		{errors.New("libvirt unavailable"), "boot", "INFRA_ERROR", domain.VerdictRE},
		{context.Canceled, "boot", "INTERRUPTED", domain.VerdictRE},
		{context.DeadlineExceeded, "check", "TIME_LIMIT", domain.VerdictTL},
		{errors.New("disk in use"), "cleanup", "CLEANUP_FAILED", domain.VerdictRE},
	}
	for _, tc := range cases {
		got := operationResult(tc.err, tc.stage)
		if got.Verdict != tc.verdict || got.Reason != tc.reason {
			t.Errorf("operationResult(%v, %q) = %+v, want %s %s", tc.err, tc.stage, got, tc.verdict, tc.reason)
		}
	}
}
