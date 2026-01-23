# Windows Explorer (Web)

A small web app that mimics Windows Explorer behavior:
- Left panel: full folder tree (expand/collapse)
- Right panel: direct children (subfolders + optional files) of the selected folder

## Tech
- Database: PostgreSQL
- Backend: Go (REST API)
- Frontend: Vue 3 (Composition API)

## Screenshot

> Put your screenshot file at `docs/screenshots/app.png` and it will render here.

![Windows Explorer UI](docs/screenshots/app.png)

## Quick start

### 1) Start PostgreSQL (no Docker)

Prereqs:
- Install PostgreSQL locally
- Make sure `psql` is available in your PATH

Initialize database + tables + seed data:

```powershell
cd "D:\Project Me\Windows Explorer"
powershell -ExecutionPolicy Bypass -File .\sql\setup.ps1 -AdminUser postgres
```

To wipe and recreate the database (dev only):

```powershell
powershell -ExecutionPolicy Bypass -File .\sql\setup.ps1 -AdminUser postgres -Reset
```

If your local Postgres uses different credentials/port, adjust the parameters.

### 2) Run backend

```bash
cd backend
# copy env
cp .env.example .env
# run
go run ./cmd/server
```

Backend runs on `http://localhost:8080`.

### 3) Run frontend

```bash
cd frontend
npm install
npm run dev
```

Frontend runs on the Vite URL it prints (usually `http://localhost:5173`).

## API
- `GET /api/tree` → full folder tree for the left panel
- `GET /api/folders/{id}/children` → direct subfolders and files for the right panel

## Notes
- Folder tree rendering is implemented from scratch (no tree UI libraries).
- Designed with repository/service layers (clean-ish separation).
