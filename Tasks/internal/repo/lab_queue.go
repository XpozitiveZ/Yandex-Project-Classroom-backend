package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"Classroom/Tasks/internal/domain"
)

const leaseDuration = "45 seconds"

type jobTarget struct {
	TaskID    string `db:"task_id"`
	Version   int32  `db:"version"`
	AttemptID string `db:"attempt_id"`
	State     string `db:"state"`
}

func (r *LabRepo) CheckpointStates(ctx context.Context, refs []domain.LabCheckpointRef) ([]domain.LabCheckpointState, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	candidates, err := json.Marshal(refs)
	if err != nil {
		return nil, err
	}
	var states []domain.LabCheckpointState
	err = r.storage.SelectContext(ctx, &states, `
		SELECT v.task_id, v.version,
			(NOT EXISTS (
				SELECT 1 FROM lab_versions newer
				WHERE newer.task_id = v.task_id AND newer.version > v.version
			) OR EXISTS (
				SELECT 1 FROM lab_jobs j
				WHERE j.task_id = v.task_id AND j.version = v.version
					AND j.state IN ('queued', 'running')
			)) AS keep
		FROM jsonb_to_recordset($1::jsonb) AS candidate(task_id uuid, version integer)
		JOIN lab_versions v USING (task_id, version)
	`, string(candidates))
	return states, err
}

func (r *LabRepo) Claim(ctx context.Context) (*domain.LabJob, error) {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var row struct {
		domain.LabJob
		RawConfig []byte `db:"config"`
	}
	err = tx.GetContext(ctx, &row, `WITH next_job AS (
		SELECT job_id FROM lab_jobs WHERE state = 'queued'
		ORDER BY created_at, job_id LIMIT 1 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE lab_jobs j SET state = 'running', lease_token = gen_random_uuid(), lease_until = NOW() + $1::interval
		FROM next_job WHERE j.job_id = next_job.job_id RETURNING j.*
	)
	SELECT j.job_id, j.lease_token, j.task_id, j.version, COALESCE(j.attempt_id::text, '') AS attempt_id,
		v.config, COALESCE(a.repository_url, '') AS repository_url,
		COALESCE(a.revision, '') AS revision, COALESCE(a.env_file, '') AS env_file
	FROM claimed j
	JOIN lab_versions v ON v.task_id = j.task_id AND v.version = j.version
	LEFT JOIN lab_attempts a ON a.attempt_id = j.attempt_id`, leaseDuration)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.RawConfig, &row.Config); err != nil {
		return nil, err
	}
	if row.AttemptID == "" {
		_, err = tx.ExecContext(ctx, `UPDATE lab_versions SET provisioning_status = 'preparing'
			WHERE task_id = $1 AND version = $2`, row.TaskID, row.Version)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE lab_attempts SET status = 'running' WHERE attempt_id = $1`, row.AttemptID)
	}
	if err != nil {
		return nil, err
	}
	return &row.LabJob, tx.Commit()
}

func (r *LabRepo) Renew(ctx context.Context, lease domain.LabLease) error {
	result, err := r.storage.ExecContext(ctx, `UPDATE lab_jobs SET lease_until = NOW() + $3::interval
		WHERE job_id = $1 AND lease_token = $2 AND state = 'running' AND lease_until > NOW()`,
		lease.JobID, lease.Token, leaseDuration)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return domain.ErrLeaseExpired
	}
	return err
}

func (r *LabRepo) Progress(ctx context.Context, lease domain.LabLease, progress domain.LabProgress) error {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var target jobTarget
	if err := tx.GetContext(ctx, &target, `SELECT task_id, version, COALESCE(attempt_id::text, '') AS attempt_id, state
		FROM lab_jobs WHERE job_id = $1 AND lease_token = $2 AND state = 'running' AND lease_until > NOW() FOR UPDATE`,
		lease.JobID, lease.Token); err != nil {
		return leaseError(err)
	}
	if target.AttemptID == "" {
		switch progress.ProvisioningStatus {
		case "preparing", "ready":
			// Claim and Finish own these transitions.
		case "worker_ready", "checker_ready":
			_, err = tx.ExecContext(ctx, `UPDATE lab_versions SET provisioning_status = $3
				WHERE task_id = $1 AND version = $2 AND provisioning_status IN ('preparing', 'worker_ready')`,
				target.TaskID, target.Version, progress.ProvisioningStatus)
		default:
			return domain.ErrInvalidInput
		}
	} else {
		if progress.ProvisioningStatus != "" {
			return domain.ErrInvalidInput
		}
		_, err = tx.ExecContext(ctx, `UPDATE lab_attempts SET phase = $2,
			test_number = COALESCE(NULLIF($3, 0), test_number),
			test_total = COALESCE(NULLIF($4, 0), test_total)
			WHERE attempt_id = $1
				AND array_position(ARRAY['', 'loading', 'starting', 'checking'], phase) <=
				    array_position(ARRAY['', 'loading', 'starting', 'checking'], $2)
				AND ($3 = 0 OR test_number IS NULL OR test_number <= $3)`,
			target.AttemptID, progress.Phase, progress.TestNumber, progress.TestTotal)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *LabRepo) Finish(ctx context.Context, lease domain.LabLease, result domain.LabResult) error {
	tx, err := r.storage.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var taskID string
	if err := tx.GetContext(ctx, &taskID, `SELECT task_id FROM lab_jobs WHERE job_id = $1 AND lease_token = $2`,
		lease.JobID, lease.Token); err != nil {
		return leaseError(err)
	}
	task, err := lockTask(ctx, tx, taskID)
	if err != nil {
		return err
	}
	var target jobTarget
	if err := tx.GetContext(ctx, &target, `SELECT task_id, version, COALESCE(attempt_id::text, '') AS attempt_id, state
		FROM lab_jobs WHERE job_id = $1 AND lease_token = $2
			AND (state = 'done' OR (state = 'running' AND lease_until > NOW())) FOR UPDATE`,
		lease.JobID, lease.Token); err != nil {
		return leaseError(err)
	}
	if target.State == "done" {
		return nil
	}
	if target.AttemptID == "" {
		provisioning := "ready"
		if result.Verdict != "OK" {
			provisioning = "error"
		}
		_, err = tx.ExecContext(ctx, `UPDATE lab_versions SET provisioning_status = $3, provisioning_message = $4,
			provisioning_stage = $5, provisioning_reason = $6 WHERE task_id = $1 AND version = $2`,
			target.TaskID, target.Version, provisioning, result.Message, result.Stage, result.Reason)
	} else {
		if result.Verdict == "OK" && (result.Score == nil || result.MaxScore == nil || task.MaxScore == nil) {
			return domain.ErrInvalidInput
		}
		var studentID string
		err = tx.GetContext(ctx, &studentID, `UPDATE lab_attempts SET status = $2, phase = '',
			verdict = $3, reason = $4, message = $5, score = $6, max_score = $7,
			revision = COALESCE(NULLIF($8, ''), revision), env_file = ''
			WHERE attempt_id = $1 RETURNING student_id`, target.AttemptID, attemptState(result),
			result.Verdict, result.Reason, result.Message, result.Score, result.MaxScore, result.Revision)
		if err == nil && result.Verdict == "OK" {
			score := scaleScore(*result.Score, *result.MaxScore, *task.MaxScore)
			_, err = tx.ExecContext(ctx, `INSERT INTO task_submissions (task_id, student_id, completed, score)
				VALUES ($1, $2, TRUE, $3) ON CONFLICT (student_id, task_id) DO UPDATE
				SET completed = TRUE, score = GREATEST(task_submissions.score, EXCLUDED.score)
				WHERE NOT task_submissions.manual_grade`, target.TaskID, studentID, score)
		}
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE lab_jobs SET state = 'done', lease_until = NULL WHERE job_id = $1`, lease.JobID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *LabRepo) Expire(ctx context.Context) error {
	_, err := r.storage.ExecContext(ctx, `WITH expired AS (
	UPDATE lab_jobs SET state = 'done', lease_token = NULL, lease_until = NULL
		WHERE state = 'running' AND lease_until <= NOW()
		RETURNING task_id, version, attempt_id
	), preparations AS (
		UPDATE lab_versions v SET provisioning_status = 'error', provisioning_message = 'Runner stopped reporting progress',
			provisioning_stage = v.provisioning_status, provisioning_reason = 'INTERRUPTED'
		FROM expired e WHERE e.attempt_id IS NULL AND (v.task_id, v.version) = (e.task_id, e.version)
	)
	UPDATE lab_attempts a SET status = 'error', phase = '', verdict = 'RE', reason = 'INTERRUPTED', env_file = ''
	FROM expired e WHERE a.attempt_id = e.attempt_id`)
	return err
}

func leaseError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrLeaseExpired
	}
	return err
}

func attemptState(result domain.LabResult) string {
	switch {
	case result.Verdict == "OK":
		return "passed"
	case result.Verdict == "TL" || result.Reason == "START_FAILED" || result.Reason == "FETCH_FAILED":
		return "failed"
	default:
		return "error"
	}
}

func scaleScore(score, sourceMax, taskMax int32) int32 {
	return int32((int64(score)*int64(taskMax) + int64(sourceMax)/2) / int64(sourceMax))
}
