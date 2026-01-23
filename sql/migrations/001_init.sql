-- Folders (adjacency list)
CREATE TABLE IF NOT EXISTS folders (
  id          BIGSERIAL PRIMARY KEY,
  parent_id   BIGINT REFERENCES folders(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_folders_parent_id ON folders(parent_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_folders_root_name ON folders(name) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_folders_child_name ON folders(parent_id, name) WHERE parent_id IS NOT NULL;

-- Files (optional bonus)
CREATE TABLE IF NOT EXISTS files (
  id          BIGSERIAL PRIMARY KEY,
  folder_id   BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  size_bytes  BIGINT NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_files_folder_id ON files(folder_id);

-- If the DB was seeded multiple times before the unique index existed,
-- remove duplicates so we can add the constraint safely.
DELETE FROM files a
USING files b
WHERE a.id > b.id
  AND a.folder_id = b.folder_id
  AND a.name = b.name;

CREATE UNIQUE INDEX IF NOT EXISTS uq_files_folder_name ON files(folder_id, name);
