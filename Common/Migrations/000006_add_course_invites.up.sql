CREATE TABLE IF NOT EXISTS course_invites (
 code TEXT PRIMARY KEY,
 course_id UUID NOT NULL REFERENCES courses(course_id) ON DELETE CASCADE,
 created_by UUID NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
 expires_at TIMESTAMP,
 max_uses INT,
 uses INT NOT NULL DEFAULT 0,
 created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS course_invites_course_id_idx ON course_invites(course_id);
