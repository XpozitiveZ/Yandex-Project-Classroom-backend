ALTER TABLE users ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user'
    CHECK (role IN ('user', 'moderator', 'admin', 'superuser'));
UPDATE users SET role = 'superuser' WHERE is_superuser = TRUE;
