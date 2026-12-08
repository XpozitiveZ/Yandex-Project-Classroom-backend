package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
)

const maxSetupSize = 64 * 1024

var aptPackagePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(:[a-z0-9]+)?$`)

type Runner interface {
	Prepare(context.Context, domain.CheckpointRef, string, []string, []byte) domain.Result
	Smoke(context.Context, domain.CheckpointRef, string, string) domain.Result
	RunAttempt(context.Context, domain.Attempt) domain.Result
}

type CLI struct {
	runner Runner
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func New(runner Runner, stdin io.Reader, stdout, stderr io.Writer) *CLI {
	return &CLI{runner: runner, stdin: stdin, stdout: stdout, stderr: stderr}
}

func (c *CLI) Run(ctx context.Context, args []string) int {
	if len(args) == 0 || (args[0] != "smoke" && args[0] != "prepare" && args[0] != "run") {
		fmt.Fprintln(c.stderr, "Usage: runner serve | runner prepare -id ID -version N | runner smoke [-id ID -version N] | runner run -id ID -version N -repository URL -check-script FILE")
		return 2
	}
	result, err := c.runOperation(ctx, args[0], args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(c.stderr, err)
		return 2
	}
	if err := json.NewEncoder(c.stdout).Encode(result); err != nil {
		fmt.Fprintln(c.stderr, err)
		return 1
	}
	switch result.Verdict {
	case domain.VerdictOK:
		return 0
	case domain.VerdictTL:
		return 124
	default:
		return 1
	}
}

func (c *CLI) runOperation(ctx context.Context, operation string, args []string) (domain.Result, error) {
	if operation == "run" {
		return c.runAttempt(ctx, args)
	}
	flags := flag.NewFlagSet(operation, flag.ContinueOnError)
	flags.SetOutput(c.stderr)
	var ref domain.CheckpointRef
	flags.StringVar(&ref.ID, "id", "", "laboratory identifier")
	flags.IntVar(&ref.Version, "version", 0, "checkpoint version")
	image := flags.String("image", config.DefaultImage, "file in Common/Images")
	timeLimit := 15 * time.Minute
	if operation == "prepare" {
		timeLimit = 25 * time.Minute
	}
	limit := flags.Duration("timeout", timeLimit, "overall operation time limit")
	var packagesFlag, setupPath, expectCheckerFile string
	if operation == "prepare" {
		flags.StringVar(&packagesFlag, "packages", "", "comma-separated APT package names")
		flags.StringVar(&setupPath, "setup-script", "", "checker setup script path, or - for stdin")
	} else {
		flags.StringVar(&expectCheckerFile, "expect-checker-file", "", "absolute guest file path expected only in checker")
	}
	if err := flags.Parse(args); err != nil {
		return domain.Result{}, err
	}
	if *limit <= 0 || flags.NArg() != 0 {
		return domain.Result{}, errors.New("specify a positive timeout and use flags for all arguments")
	}
	if (operation == "prepare" || ref.ID != "" || ref.Version != 0) && !ref.Valid() {
		return domain.Result{}, errors.New("specify a lowercase laboratory ID and a positive version together")
	}
	if !imageName(*image) {
		return domain.Result{}, errors.New("specify a file name in Common/Images")
	}
	if expectCheckerFile != "" && (!ref.Valid() || !path.IsAbs(expectCheckerFile) || strings.ContainsRune(expectCheckerFile, 0)) {
		return domain.Result{}, errors.New("-expect-checker-file requires a checkpoint and an absolute guest file path")
	}
	packages, err := parsePackages(packagesFlag)
	if err != nil {
		return domain.Result{}, err
	}
	setup, err := c.readSetupScript(setupPath)
	if err != nil {
		return domain.Result{}, err
	}

	attempt, cancel := context.WithTimeout(ctx, *limit)
	defer cancel()
	imagePath := filepath.Join(config.ImagesDir, *image)
	if operation == "prepare" {
		return c.runner.Prepare(attempt, ref, imagePath, packages, setup), nil
	}
	return c.runner.Smoke(attempt, ref, imagePath, expectCheckerFile), nil
}

func parsePackages(input string) ([]string, error) {
	if strings.TrimSpace(input) == "" {
		return nil, nil
	}
	packages := strings.Split(input, ",")
	if len(packages) > 50 {
		return nil, errors.New("specify at most 50 APT packages")
	}
	for i, pkg := range packages {
		packages[i] = strings.TrimSpace(pkg)
		if !aptPackagePattern.MatchString(packages[i]) {
			return nil, fmt.Errorf("invalid APT package name %q", pkg)
		}
	}
	return packages, nil
}

func (c *CLI) readSetupScript(name string) ([]byte, error) {
	return c.readInput(name, maxSetupSize, "setup.sh")
}

func (c *CLI) readInput(name string, limit int64, label string) ([]byte, error) {
	if name == "" {
		return nil, nil
	}
	input := c.stdin
	if name != "-" {
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		input = file
	}
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds %d KiB", label, limit/1024)
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), nil
}

func imageName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name
}
