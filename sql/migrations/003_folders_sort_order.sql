-- Add explicit ordering for folders within a parent
ALTER TABLE folders
  ADD COLUMN IF NOT EXISTS sort_order BIGINT NOT NULL DEFAULT 0;

-- Backfill for existing rows (stable, keeps current approximate order)
UPDATE folders
SET sort_order = id
WHERE sort_order = 0;
