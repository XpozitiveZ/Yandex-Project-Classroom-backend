DROP TABLE lab_jobs;
DROP TABLE lab_attempts;
DROP TABLE lab_versions;

ALTER TABLE task_submissions DROP COLUMN manual_grade, DROP COLUMN score;
ALTER TABLE tasks DROP CONSTRAINT lab_requires_max_score, DROP COLUMN max_score, DROP COLUMN task_type;
