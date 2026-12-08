package controller

import (
	"strings"
	"testing"
	"unicode/utf8"

	"Classroom/Runner/internal/domain"
)

func TestResultUpdateKeepsFailureAtEndOfOutput(t *testing.T) {
	const failure = "docker compose: failed to start the container"
	result := domain.Result{
		Verdict: domain.VerdictRE,
		Reason:  "START_FAILED",
		Message: strings.Repeat("Загрузка слоя\n", 300) + failure,
	}
	update := resultUpdate(nil, result)
	if len(update.Message) > resultMessageLimit || !utf8.ValidString(update.Message) {
		t.Fatalf("invalid result message of %d bytes", len(update.Message))
	}
	if !strings.HasSuffix(update.Message, failure) {
		t.Fatalf("failure was truncated: %q", update.Message)
	}
}
