-- Add content storage + metadata for files
ALTER TABLE files
  ADD COLUMN IF NOT EXISTS mime_type TEXT NOT NULL DEFAULT 'application/octet-stream';

ALTER TABLE files
  ADD COLUMN IF NOT EXISTS content BYTEA;

ALTER TABLE files
  ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- Helpful for name search (simple case-insensitive matching)
CREATE INDEX IF NOT EXISTS idx_files_name_lower ON files ((lower(name)));
CREATE INDEX IF NOT EXISTS idx_folders_name_lower ON folders ((lower(name)));
