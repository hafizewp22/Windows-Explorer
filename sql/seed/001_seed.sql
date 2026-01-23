-- Sample folder tree
-- Root level
INSERT INTO folders (id, parent_id, name) VALUES
  (1, NULL, 'C:'),
  (2, NULL, 'D:')
ON CONFLICT DO NOTHING;

-- Under C:
INSERT INTO folders (id, parent_id, name) VALUES
  (10, 1, 'Users'),
  (11, 1, 'Program Files'),
  (12, 1, 'Windows')
ON CONFLICT DO NOTHING;

-- Under C:\Users
INSERT INTO folders (id, parent_id, name) VALUES
  (20, 10, 'Alice'),
  (21, 10, 'Bob')
ON CONFLICT DO NOTHING;

-- Under C:\Users\Alice
INSERT INTO folders (id, parent_id, name) VALUES
  (30, 20, 'Documents'),
  (31, 20, 'Downloads'),
  (32, 20, 'Pictures')
ON CONFLICT DO NOTHING;

-- Under D:
INSERT INTO folders (id, parent_id, name) VALUES
  (40, 2, 'Projects'),
  (41, 2, 'Media')
ON CONFLICT DO NOTHING;

-- Files
INSERT INTO files (folder_id, name, size_bytes) VALUES
  (30, 'resume.docx', 120034),
  (30, 'notes.txt', 2048),
  (31, 'installer.exe', 10485760),
  (41, 'movie.mp4', 734003200)
ON CONFLICT (folder_id, name) DO NOTHING;

-- Important: because we insert folders with explicit IDs above, the BIGSERIAL
-- sequence may be behind. Reset sequences so subsequent inserts don't hit
-- duplicate primary keys.
SELECT setval(pg_get_serial_sequence('folders', 'id'), (SELECT COALESCE(MAX(id), 1) FROM folders));
SELECT setval(pg_get_serial_sequence('files', 'id'), (SELECT COALESCE(MAX(id), 1) FROM files));
