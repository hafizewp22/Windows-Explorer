-- Public links for sharing outside (no login)

CREATE TABLE IF NOT EXISTS file_public_links (
  token      TEXT PRIMARY KEY,
  file_id    BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  permission TEXT NOT NULL DEFAULT 'view',
  created_by BIGINT NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at TIMESTAMPTZ NULL
);

CREATE TABLE IF NOT EXISTS folder_public_links (
  token      TEXT PRIMARY KEY,
  folder_id  BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  permission TEXT NOT NULL DEFAULT 'view',
  created_by BIGINT NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at TIMESTAMPTZ NULL
);

-- Only one active public link per file/folder at a time
CREATE UNIQUE INDEX IF NOT EXISTS uq_file_public_links_active
  ON file_public_links(file_id)
  WHERE revoked_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_folder_public_links_active
  ON folder_public_links(folder_id)
  WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_file_public_links_token_active
  ON file_public_links(token)
  WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS ix_folder_public_links_token_active
  ON folder_public_links(token)
  WHERE revoked_at IS NULL;
