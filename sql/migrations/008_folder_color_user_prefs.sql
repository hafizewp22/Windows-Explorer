-- Folder color + user preferences

-- Folder color (hex string like #RRGGBB)
ALTER TABLE folders
  ADD COLUMN IF NOT EXISTS color TEXT;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_folders_color_hex'
  ) THEN
    ALTER TABLE folders
      ADD CONSTRAINT chk_folders_color_hex
      CHECK (color IS NULL OR color ~ '^#[0-9A-Fa-f]{6}$');
  END IF;
END $$;

-- User preference: code viewer color mode
ALTER TABLE users
  ADD COLUMN IF NOT EXISTS code_color_mode TEXT NOT NULL DEFAULT 'plain';

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_users_code_color_mode'
  ) THEN
    ALTER TABLE users
      ADD CONSTRAINT chk_users_code_color_mode
      CHECK (code_color_mode IN ('plain','color'));
  END IF;
END $$;
