package repo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	githubURL = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+/?$`)
	commitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

type Snapshot struct {
	Revision string
	Archive  string
}

func FetchGitHub(ctx context.Context, dir, url, revision string) (Snapshot, error) {
	if !githubURL.MatchString(url) {
		return Snapshot{}, errors.New("use an HTTPS URL of a public GitHub repository")
	}
	url = strings.TrimSuffix(url, "/")
	name := filepath.Base(url)
	if name == "." || name == ".." || strings.TrimSuffix(name, ".git") == "" {
		return Snapshot{}, errors.New("invalid GitHub repository name")
	}
	revision = strings.ToLower(revision)
	if revision != "" && !commitSHA.MatchString(revision) {
		return Snapshot{}, errors.New("revision must be a full 40-character commit SHA")
	}
	ref := revision
	if ref == "" {
		ref = "HEAD"
	}
	gitDir := filepath.Join(dir, "solution.git")
	if _, err := git(ctx, "init", "--quiet", "--bare", gitDir); err != nil {
		return Snapshot{}, err
	}
	if _, err := git(ctx, "--git-dir", gitDir, "fetch", "--quiet", "--depth=1", "--no-tags", "--", url, ref); err != nil {
		return Snapshot{}, err
	}
	out, err := git(ctx, "--git-dir", gitDir, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return Snapshot{}, err
	}
	sha := strings.TrimSpace(out)
	if !commitSHA.MatchString(sha) || (revision != "" && sha != revision) {
		return Snapshot{}, errors.New("Git did not return the requested commit")
	}
	archive := filepath.Join(dir, "solution.tar")
	if _, err := git(ctx, "--git-dir", gitDir, "archive", "--format=tar", "--output="+archive, sha); err != nil {
		return Snapshot{Revision: sha}, err
	}
	return Snapshot{Revision: sha, Archive: archive}, nil
}

func git(ctx context.Context, args ...string) (string, error) {
	// Keep host Git configuration and credentials outside the fetch process.
	cmd := exec.CommandContext(ctx, "git", append([]string{
		"-c", "http.followRedirects=false", "-c", "protocol.allow=never", "-c", "protocol.https.allow=always",
	}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("git: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
