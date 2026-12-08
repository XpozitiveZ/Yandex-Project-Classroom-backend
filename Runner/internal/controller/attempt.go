package controller

import (
	"context"
	"errors"
	"flag"
	"path/filepath"
	"time"

	"Classroom/Runner/internal/config"
	"Classroom/Runner/internal/domain"
)

func (c *CLI) runAttempt(ctx context.Context, args []string) (domain.Result, error) {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.SetOutput(c.stderr)
	var attempt domain.Attempt
	flags.StringVar(&attempt.ID, "id", "", "laboratory identifier")
	flags.IntVar(&attempt.Version, "version", 0, "checkpoint version")
	flags.StringVar(&attempt.Repository, "repository", "", "HTTPS public GitHub repository URL")
	flags.StringVar(&attempt.Revision, "revision", "", "full commit SHA (defaults to HEAD)")
	network := flags.String("network", string(domain.NetworkIsolated), "network profile: isolated or nat")
	check := flags.String("check-script", "", "checker script file path, or - for stdin")
	envFile := flags.String("env-file", "", "file to deliver as the submission's .env")
	workerImage := flags.String("worker-image", "", "optional image from Common/Images for the nested VM")
	limit := flags.Duration("timeout", 15*time.Minute, "overall attempt time limit")
	if err := flags.Parse(args); err != nil {
		return domain.Result{}, err
	}
	if flags.NArg() != 0 || *limit <= 0 {
		return domain.Result{}, errors.New("specify a positive timeout and use flags for all arguments")
	}
	if !attempt.CheckpointRef.Valid() || attempt.Repository == "" || *check == "" {
		return domain.Result{}, errors.New("-id, -version, -repository and -check-script are required")
	}
	attempt.Network = domain.NetworkProfile(*network)
	if attempt.Network != domain.NetworkIsolated && attempt.Network != domain.NetworkNAT {
		return domain.Result{}, errors.New("-network must be isolated or nat")
	}
	if *workerImage != "" {
		if !imageName(*workerImage) {
			return domain.Result{}, errors.New("specify a file name in Common/Images")
		}
		attempt.WorkerImage = filepath.Join(config.ImagesDir, *workerImage)
	}
	if *check == "-" && *envFile == "-" {
		return domain.Result{}, errors.New("stdin can only provide one file")
	}
	var err error
	attempt.CheckScript, err = c.readInput(*check, 64*1024, "check.py")
	if err != nil {
		return domain.Result{}, err
	}
	if len(attempt.CheckScript) == 0 {
		return domain.Result{}, errors.New("check.py is empty")
	}
	if *envFile != "" {
		attempt.Environment, err = c.readInput(*envFile, 16*1024, ".env")
		if err != nil {
			return domain.Result{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, *limit)
	defer cancel()
	return c.runner.RunAttempt(ctx, attempt), nil
}
