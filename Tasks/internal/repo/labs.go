package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"Classroom/Tasks/internal/domain"

	"github.com/jmoiron/sqlx"
)

type LabRepo struct {
	storage *sqlx.DB
}

func NewLabRepo(storage *sqlx.DB) *LabRepo {
	return &LabRepo{storage: storage}
}

type storedLab struct {
	domain.LabDetails
	RawConfig []byte `db:"config"`
}

const currentLab = `SELECT v.task_id, v.version, t.max_score,
	v.config, v.provisioning_status, v.provisioning_message, v.provisioning_stage, v.provisioning_reason
	FROM lab_versions v JOIN tasks t ON t.task_id = v.task_id
	WHERE v.task_id = $1 ORDER BY v.version DESC LIMIT 1`

func (r *LabRepo) Get(ctx context.Context, taskID string) (domain.LabDetails, error) {
	var lab storedLab
	if err := r.storage.GetContext(ctx, &lab, currentLab, taskID); err != nil {
		return domain.LabDetails{}, notFound(err)
	}
	err := json.Unmarshal(lab.RawConfig, &lab.Config)
	return lab.LabDetails, err
}

func enqueuePreparation(ctx context.Context, tx *sqlx.Tx, taskID string, version int32, config string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO lab_versions (task_id, version, config)
		VALUES ($1, $2, $3)`, taskID, version, config); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO lab_jobs (task_id, version) VALUES ($1, $2)`, taskID, version)
	return err
}

func (r *LabRepo) Reset(ctx context.Context, taskID string) (int32, error) {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := lockTask(ctx, tx, taskID); err != nil {
		return 0, err
	}
	var lab storedLab
	if err := tx.GetContext(ctx, &lab, currentLab, taskID); err != nil {
		return 0, notFound(err)
	}
	version := lab.Version + 1
	if err := enqueuePreparation(ctx, tx, taskID, version, string(lab.RawConfig)); err != nil {
		return 0, err
	}
	return version, tx.Commit()
}

const attemptColumns = `attempt_id, task_id, student_id, checkpoint_version,
	repository_url, revision, status, phase, test_number, test_total, verdict, reason,
	message, score, max_score, submitted_at`

func (r *LabRepo) Submit(ctx context.Context, submission domain.LabSubmission) (domain.LabAttempt, error) {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return domain.LabAttempt{}, err
	}
	defer tx.Rollback()

	task, err := lockTask(ctx, tx, submission.TaskID)
	if err != nil {
		return domain.LabAttempt{}, err
	}
	enrolled, err := isEnrolled(ctx, tx, task.CourseID, submission.StudentID)
	if err != nil {
		return domain.LabAttempt{}, err
	}
	if !enrolled {
		return domain.LabAttempt{}, domain.ErrPermissionDenied
	}
	var lab storedLab
	if err := tx.GetContext(ctx, &lab, currentLab, submission.TaskID); err != nil {
		return domain.LabAttempt{}, notFound(err)
	}
	if lab.ProvisioningStatus != "ready" {
		return domain.LabAttempt{}, domain.ErrConflict
	}
	var attempt domain.LabAttempt
	err = tx.GetContext(ctx, &attempt, `INSERT INTO lab_attempts
		(task_id, student_id, checkpoint_version, repository_url, revision, env_file)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (task_id, student_id) WHERE status IN ('queued', 'running') DO NOTHING
		RETURNING `+attemptColumns,
		submission.TaskID, submission.StudentID, lab.Version,
		submission.RepositoryURL, submission.Revision, submission.EnvFile)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.LabAttempt{}, domain.ErrConflict
	}
	if err != nil {
		return domain.LabAttempt{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO lab_jobs (task_id, version, attempt_id)
		VALUES ($1, $2, $3)`, submission.TaskID, lab.Version, attempt.ID); err != nil {
		return domain.LabAttempt{}, err
	}
	return attempt, tx.Commit()
}

func (r *LabRepo) ListAttempts(ctx context.Context, taskID string, studentID *string) ([]domain.LabAttempt, error) {
	var found bool
	if err := r.storage.GetContext(ctx, &found, `SELECT EXISTS (SELECT 1 FROM lab_versions WHERE task_id = $1)`, taskID); err != nil {
		return nil, err
	}
	if !found {
		return nil, domain.ErrNotFound
	}
	attempts := make([]domain.LabAttempt, 0)
	err := r.storage.SelectContext(ctx, &attempts, `SELECT `+attemptColumns+`
		FROM lab_attempts WHERE task_id = $1 AND ($2::uuid IS NULL OR student_id = $2)
		ORDER BY submitted_at DESC, attempt_id`, taskID, studentID)
	return attempts, err
}

func (r *LabRepo) Grade(ctx context.Context, grade domain.TaskStatus) (domain.TaskStatus, error) {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return domain.TaskStatus{}, err
	}
	defer tx.Rollback()

	task, err := lockTask(ctx, tx, grade.TaskID)
	if err != nil {
		return domain.TaskStatus{}, err
	}
	enrolled, err := isEnrolled(ctx, tx, task.CourseID, grade.UserID)
	if err != nil {
		return domain.TaskStatus{}, err
	}
	if !enrolled {
		return domain.TaskStatus{}, domain.ErrNotFound
	}
	if task.MaxScore == nil {
		return domain.TaskStatus{}, domain.ErrConflict
	}
	if grade.Score == nil || *grade.Score < 0 || *grade.Score > *task.MaxScore {
		return domain.TaskStatus{}, domain.ErrInvalidInput
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO task_submissions
		(task_id, student_id, completed, score, manual_grade) VALUES ($1, $2, $3, $4, TRUE)
		ON CONFLICT (student_id, task_id) DO UPDATE
		SET completed = EXCLUDED.completed, score = EXCLUDED.score, manual_grade = TRUE`,
		grade.TaskID, grade.UserID, grade.Completed, grade.Score); err != nil {
		return domain.TaskStatus{}, err
	}
	grade.MaxScore = task.MaxScore
	return grade, tx.Commit()
}

func lockTask(ctx context.Context, tx *sqlx.Tx, taskID string) (Task, error) {
	var task Task
	err := tx.GetContext(ctx, &task, `SELECT * FROM tasks WHERE task_id = $1 FOR UPDATE`, taskID)
	return task, notFound(err)
}

func isEnrolled(ctx context.Context, tx *sqlx.Tx, courseID, studentID string) (bool, error) {
	var enrolled bool
	err := tx.GetContext(ctx, &enrolled, `SELECT EXISTS (
		SELECT 1 FROM enrollments WHERE course_id = $1 AND student_id = $2
	)`, courseID, studentID)
	return enrolled, err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
