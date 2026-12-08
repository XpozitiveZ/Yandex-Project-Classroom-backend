package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"Classroom/Tasks/internal/domain"
)

var (
	packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(:[a-z0-9]+)?$`)
	imageName   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
	repository  = regexp.MustCompile(`^https://github\.com/[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_.-]+/?$`)
	revision    = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)
)

type LabRepository interface {
	Get(context.Context, string) (domain.LabDetails, error)
	Reset(context.Context, string) (int32, error)
	Submit(context.Context, domain.LabSubmission) (domain.LabAttempt, error)
	ListAttempts(context.Context, string, *string) ([]domain.LabAttempt, error)
	Grade(context.Context, domain.TaskStatus) (domain.TaskStatus, error)
}

type LabService struct {
	repo      LabRepository
	imagesDir string
}

func NewLabService(repo LabRepository, imagesDir string) *LabService {
	return &LabService{repo: repo, imagesDir: imagesDir}
}

func (s *LabService) Images() ([]string, error) {
	entries, err := os.ReadDir(s.imagesDir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	images := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Type().IsRegular() && imageName.MatchString(entry.Name()) {
			// A Docker bind directory can contain a placeholder or documentation.
			switch strings.ToLower(filepath.Ext(entry.Name())) {
			case ".img", ".qcow2", ".raw", ".qcow", ".vmdk", ".vhd", ".vhdx", ".vdi":
				images = append(images, entry.Name())
			}
		}
	}
	return images, nil
}

func (s *LabService) ValidateConfig(config *domain.LabConfig) error {
	if config == nil || config.Template != domain.VMTemplate || strings.TrimSpace(config.CheckScript) == "" {
		return fmt.Errorf("%w: specify virtual-machines and a check script", domain.ErrInvalidInput)
	}
	if config.Network == "" {
		config.Network = "isolated"
	}
	if config.Network != "isolated" && config.Network != "nat" {
		return fmt.Errorf("%w: invalid network profile", domain.ErrInvalidInput)
	}
	if config.TimeoutSeconds < 1 {
		return fmt.Errorf("%w: timeout_seconds must be positive", domain.ErrInvalidInput)
	}
	if !validText(config.SetupScript, 64*1024) || !validText(config.CheckScript, 64*1024) {
		return fmt.Errorf("%w: scripts must be UTF-8 and at most 64 KiB each", domain.ErrInvalidInput)
	}
	if len(config.Packages) > 50 {
		return fmt.Errorf("%w: too many APT packages", domain.ErrInvalidInput)
	}
	for _, pkg := range config.Packages {
		if !packageName.MatchString(pkg) {
			return fmt.Errorf("%w: invalid APT package name", domain.ErrInvalidInput)
		}
	}
	if err := s.validateImage(config.Image); err != nil {
		return err
	}
	if config.WorkerImage != "" {
		return s.validateImage(config.WorkerImage)
	}
	return nil
}

func (s *LabService) validateImage(name string) error {
	if !imageName.MatchString(name) {
		return fmt.Errorf("%w: invalid image name", domain.ErrInvalidInput)
	}
	images, err := s.Images()
	if err != nil {
		return err
	}
	for _, image := range images {
		if name == image {
			return nil
		}
	}
	return fmt.Errorf("%w: image is missing from the catalog", domain.ErrInvalidInput)
}

func (s *LabService) Get(ctx context.Context, taskID string, teacher bool) (domain.LabDetails, error) {
	lab, err := s.repo.Get(ctx, taskID)
	if !teacher {
		lab.Config.CheckScript = ""
		lab.Config.SetupScript = ""
		lab.ProvisioningMessage = ""
		lab.ProvisioningStage = ""
		lab.ProvisioningReason = ""
	}
	return lab, err
}

func (s *LabService) Reset(ctx context.Context, taskID string) (int32, error) {
	return s.repo.Reset(ctx, taskID)
}

func (s *LabService) Submit(ctx context.Context, submission domain.LabSubmission) (domain.LabAttempt, error) {
	if len(submission.RepositoryURL) > 2048 || !repository.MatchString(submission.RepositoryURL) ||
		(submission.Revision != "" && !revision.MatchString(submission.Revision)) || !validText(submission.EnvFile, 16*1024) {
		return domain.LabAttempt{}, fmt.Errorf("%w: invalid GitHub URL, commit SHA, or .env file", domain.ErrInvalidInput)
	}
	submission.Revision = strings.ToLower(submission.Revision)
	return s.repo.Submit(ctx, submission)
}

func (s *LabService) ListAttempts(ctx context.Context, taskID string, studentID *string) ([]domain.LabAttempt, error) {
	attempts, err := s.repo.ListAttempts(ctx, taskID, studentID)
	if studentID != nil {
		for i := range attempts {
			attempts[i].Message = ""
		}
	}
	return attempts, err
}

func (s *LabService) Grade(ctx context.Context, grade domain.TaskStatus) (domain.TaskStatus, error) {
	return s.repo.Grade(ctx, grade)
}

func validText(text string, maxBytes int) bool {
	return len(text) <= maxBytes && utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}
