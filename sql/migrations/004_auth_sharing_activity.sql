-- Users
CREATE TABLE IF NOT EXISTS users (
  id            BIGSERIAL PRIMARY KEY,
  email         TEXT NOT NULL,
  display_name  TEXT NOT NULL DEFAULT '',
  password_hash TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_email ON users (lower(email));

-- Create a default "system" user (id=1) used as owner for seeded data
INSERT INTO users (id, email, display_name, password_hash)
VALUES (1, 'system@local', 'System', NULL)
ON CONFLICT (id) DO NOTHING;

-- Ownership columns
ALTER TABLE folders
  ADD COLUMN IF NOT EXISTS created_by BIGINT NOT NULL DEFAULT 1 REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE files
  ADD COLUMN IF NOT EXISTS created_by BIGINT NOT NULL DEFAULT 1 REFERENCES users(id) ON DELETE SET NULL;

-- Backfill existing rows
UPDATE folders SET created_by = 1 WHERE created_by IS NULL;
UPDATE files SET created_by = 1 WHERE created_by IS NULL;

-- Sharing (folder)
CREATE TABLE IF NOT EXISTS folder_shares (
  id         BIGSERIAL PRIMARY KEY,
  folder_id  BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  permission TEXT NOT NULL CHECK (permission IN ('view','edit')),
  created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_folder_shares_folder_user ON folder_shares(folder_id, user_id);
CREATE INDEX IF NOT EXISTS idx_folder_shares_user ON folder_shares(user_id);

-- Sharing (file)
CREATE TABLE IF NOT EXISTS file_shares (
  id         BIGSERIAL PRIMARY KEY,
  file_id    BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  permission TEXT NOT NULL CHECK (permission IN ('view','edit')),
  created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_file_shares_file_user ON file_shares(file_id, user_id);
CREATE INDEX IF NOT EXISTS idx_file_shares_user ON file_shares(user_id);

-- Comments
CREATE TABLE IF NOT EXISTS folder_comments (
  id         BIGSERIAL PRIMARY KEY,
  folder_id  BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  user_id    BIGINT REFERENCES users(id) ON DELETE SET NULL,
  body       TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_folder_comments_folder ON folder_comments(folder_id, created_at DESC);

CREATE TABLE IF NOT EXISTS file_comments (
  id         BIGSERIAL PRIMARY KEY,
  file_id    BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  user_id    BIGINT REFERENCES users(id) ON DELETE SET NULL,
  body       TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_file_comments_file ON file_comments(file_id, created_at DESC);

-- Activity logs (audit)
CREATE TABLE IF NOT EXISTS activity_logs (
  id            BIGSERIAL PRIMARY KEY,
  resource_type TEXT NOT NULL CHECK (resource_type IN ('folder','file')),
  resource_id   BIGINT NOT NULL,
  action        TEXT NOT NULL,
  actor_id      BIGINT REFERENCES users(id) ON DELETE SET NULL,
  details       JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_activity_logs_resource_time ON activity_logs(resource_type, resource_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_activity_logs_actor_time ON activity_logs(actor_id, created_at DESC);
