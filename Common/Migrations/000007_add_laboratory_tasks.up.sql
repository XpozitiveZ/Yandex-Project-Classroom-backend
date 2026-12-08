ALTER TABLE tasks
    ADD COLUMN task_type TEXT NOT NULL DEFAULT 'checkbox' CHECK (task_type IN ('checkbox', 'lab')),
    ADD COLUMN max_score INTEGER CHECK (max_score > 0),
    ADD CONSTRAINT lab_requires_max_score CHECK (task_type <> 'lab' OR max_score IS NOT NULL);

ALTER TABLE task_submissions
    ADD COLUMN score INTEGER CHECK (score >= 0),
    ADD COLUMN manual_grade BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE lab_versions (
    task_id UUID NOT NULL REFERENCES tasks(task_id) ON DELETE CASCADE,
    version INTEGER NOT NULL CHECK (version > 0),
    config JSONB NOT NULL,
    provisioning_status TEXT NOT NULL DEFAULT 'not_prepared'
        CHECK (provisioning_status IN ('not_prepared', 'preparing', 'worker_ready', 'checker_ready', 'ready', 'error')),
    provisioning_message TEXT NOT NULL DEFAULT '',
    provisioning_stage TEXT NOT NULL DEFAULT '',
    provisioning_reason TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (task_id, version)
);

CREATE TABLE lab_attempts (
    attempt_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL,
    student_id UUID NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    checkpoint_version INTEGER NOT NULL,
    repository_url TEXT NOT NULL,
    revision TEXT NOT NULL DEFAULT '',
    env_file TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'passed', 'failed', 'error')),
    phase TEXT NOT NULL DEFAULT '' CHECK (phase IN ('', 'loading', 'starting', 'checking')),
    test_number INTEGER CHECK (test_number > 0),
    test_total INTEGER CHECK (test_total >= test_number),
    verdict TEXT NOT NULL DEFAULT '' CHECK (verdict IN ('', 'OK', 'RE', 'TL')),
    reason TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',
    score INTEGER CHECK (score >= 0),
    max_score INTEGER CHECK (max_score > 0 AND max_score >= score),
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (task_id, checkpoint_version) REFERENCES lab_versions(task_id, version) ON DELETE CASCADE,
    UNIQUE (attempt_id, task_id, checkpoint_version)
);

CREATE UNIQUE INDEX lab_attempts_one_active
    ON lab_attempts(task_id, student_id) WHERE status IN ('queued', 'running');
CREATE INDEX lab_attempts_history ON lab_attempts(task_id, submitted_at DESC, attempt_id);

CREATE TABLE lab_jobs (
    job_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL,
    version INTEGER NOT NULL,
    attempt_id UUID UNIQUE,
    state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'done')),
    lease_token UUID,
    lease_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (task_id, version) REFERENCES lab_versions(task_id, version) ON DELETE CASCADE,
    FOREIGN KEY (attempt_id, task_id, version)
        REFERENCES lab_attempts(attempt_id, task_id, checkpoint_version) ON DELETE CASCADE
);

CREATE UNIQUE INDEX lab_jobs_one_prepare ON lab_jobs(task_id, version) WHERE attempt_id IS NULL;
CREATE INDEX lab_jobs_queue ON lab_jobs(created_at, job_id) WHERE state = 'queued';
CREATE INDEX lab_jobs_expiry ON lab_jobs(lease_until) WHERE state = 'running';
