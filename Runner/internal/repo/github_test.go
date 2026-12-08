package repo

import (
	"context"
	"testing"
)

func TestFetchRejectsNonGitHubInputs(t *testing.T) {
	for _, url := range []string{
		"file:///var/git/project", "http://github.com/account/project", "https://github.com.evil.test/account/project",
		"https://name@github.com/account/project", "https://github.com/account/../", "https://github.com/account/project?ref=main",
	} {
		if _, err := FetchGitHub(context.Background(), t.TempDir(), url, ""); err == nil {
			t.Errorf("accepted %q", url)
		}
	}
	if _, err := FetchGitHub(context.Background(), t.TempDir(), "https://github.com/account/project", "HEAD"); err == nil {
		t.Error("accepted HEAD as an explicit revision")
	}
}
