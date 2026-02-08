-- Make name uniqueness apply only to non-deleted rows.
-- This allows recreating a folder/file with the same name after it was moved to Trash.

-- Folders
DROP INDEX IF EXISTS uq_folders_root_name;
DROP INDEX IF EXISTS uq_folders_child_name;

CREATE UNIQUE INDEX IF NOT EXISTS uq_folders_root_name
  ON folders(name)
  WHERE parent_id IS NULL AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_folders_child_name
  ON folders(parent_id, name)
  WHERE parent_id IS NOT NULL AND deleted_at IS NULL;

-- Files
DROP INDEX IF EXISTS uq_files_folder_name;

CREATE UNIQUE INDEX IF NOT EXISTS uq_files_folder_name
  ON files(folder_id, name)
  WHERE deleted_at IS NULL;
