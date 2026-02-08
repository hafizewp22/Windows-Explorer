package uploadzip

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/acl"
	"windows-explorer-backend/internal/auth"
	"windows-explorer-backend/internal/files"
	"windows-explorer-backend/internal/folders"
)

type Handler struct {
	folderRepo *folders.Repository
	folderSvc  *folders.Service
	fileSvc    *files.Service
	acl        *acl.Repository

	maxUnpackedBytes int64
	maxEntries       int

	jobs *jobStore
}

func NewHandler(folderRepo *folders.Repository, folderSvc *folders.Service, fileSvc *files.Service, aclRepo *acl.Repository, maxUnpackedBytes int64, maxEntries int) *Handler {
	if maxEntries <= 0 {
		maxEntries = 20000
	}
	return &Handler{
		folderRepo:       folderRepo,
		folderSvc:        folderSvc,
		fileSvc:          fileSvc,
		acl:              aclRepo,
		maxUnpackedBytes: maxUnpackedBytes,
		maxEntries:       maxEntries,
		jobs:             newJobStore(),
	}
}

type ZipJobStatus string

const (
	ZipJobQueued     ZipJobStatus = "queued"
	ZipJobExtracting ZipJobStatus = "extracting"
	ZipJobDone       ZipJobStatus = "done"
	ZipJobError      ZipJobStatus = "error"
)

type ZipJob struct {
	ID             string       `json:"id"`
	UserID         int64        `json:"-"`
	FolderID       int64        `json:"folderId"`
	Status         ZipJobStatus `json:"status"`
	Error          string       `json:"error,omitempty"`
	ConflictMode   string       `json:"conflictMode"`
	TotalEntries   int          `json:"totalEntries"`
	DoneEntries    int          `json:"doneEntries"`
	TotalBytes     int64        `json:"totalBytes"`
	DoneBytes      int64        `json:"doneBytes"`
	FoldersCreated int          `json:"foldersCreated"`
	FilesUploaded  int          `json:"filesUploaded"`
	CreatedAt      time.Time    `json:"createdAt"`
	UpdatedAt      time.Time    `json:"updatedAt"`
	FinishedAt     *time.Time   `json:"finishedAt,omitempty"`
}

type jobStore struct {
	mu   sync.RWMutex
	jobs map[string]*ZipJob
}

func newJobStore() *jobStore {
	return &jobStore{jobs: map[string]*ZipJob{}}
}

func newJobID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *jobStore) create(job *ZipJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = job
}

func (s *jobStore) get(id string) (*ZipJob, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	return j, ok
}

func (s *jobStore) update(id string, fn func(j *ZipJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return
	}
	fn(j)
	j.UpdatedAt = time.Now()
}

func (h *Handler) GetJob(c echo.Context) error {
	userID, ok := auth.UserIDFromContext(c)
	if !ok || userID <= 0 {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	jobID := strings.TrimSpace(c.Param("id"))
	if jobID == "" {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid job id"})
	}

	job, ok := h.jobs.get(jobID)
	if !ok {
		return c.JSON(http.StatusNotFound, map[string]any{"error": "not found"})
	}
	if job.UserID != userID {
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	return c.JSON(http.StatusOK, job)
}

type UploadZipResponse struct {
	JobID string `json:"jobId"`
}

func (h *Handler) UploadZip(c echo.Context) error {
	userID, ok := auth.UserIDFromContext(c)
	if !ok || userID <= 0 {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	allowed, err := h.acl.CanEditFolder(c.Request().Context(), folderID, userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	if !allowed {
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	mode := strings.ToLower(strings.TrimSpace(c.QueryParam("conflict")))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(c.FormValue("conflict")))
	}
	if mode == "" {
		mode = "keep_both"
	}
	if mode != "error" && mode != "replace" && mode != "keep_both" {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid conflict mode"})
	}

	fh, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "missing file"})
	}

	src, err := fh.Open()
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "cannot open file"})
	}
	defer src.Close()

	tmp, err := os.CreateTemp("", "upload-*.zip")
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": "cannot create temp file"})
	}
	tmpName := tmp.Name()
	cleanupTmp := true
	defer func() {
		_ = tmp.Close()
		if cleanupTmp {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, src); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "cannot read upload"})
	}
	if _, err := tmp.Seek(0, 0); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": "cannot process upload"})
	}
	st, err := tmp.Stat()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": "cannot stat upload"})
	}

	zr, err := zip.NewReader(tmp, st.Size())
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid zip"})
	}

	// Pre-compute totals for progress UI.
	totalEntries := 0
	var totalBytes int64
	for _, f := range zr.File {
		totalEntries++
		if totalEntries > h.maxEntries {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "zip has too many entries"})
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		name = strings.TrimLeft(name, "/")
		name = strings.TrimPrefix(name, "./")
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		clean := path.Clean(name)
		if clean == "." || clean == "" {
			continue
		}
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid zip path"})
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(clean, "/") {
			continue
		}
		uncompressed := int64(f.UncompressedSize64)
		if uncompressed > 0 {
			totalBytes += uncompressed
		}
		if h.maxUnpackedBytes > 0 && totalBytes > h.maxUnpackedBytes {
			return c.JSON(http.StatusRequestEntityTooLarge, map[string]any{"error": "zip contents too large"})
		}
	}

	jobID := newJobID()
	now := time.Now()
	job := &ZipJob{
		ID:           jobID,
		UserID:       userID,
		FolderID:     folderID,
		Status:       ZipJobQueued,
		ConflictMode: mode,
		TotalEntries: totalEntries,
		TotalBytes:   totalBytes,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	h.jobs.create(job)

	// IMPORTANT: extraction runs in background; do NOT delete temp file here.
	cleanupTmp = false
	_ = tmp.Close()
	go h.extractZipJob(tmpName, st.Size(), folderID, userID, mode, jobID)

	return c.JSON(http.StatusAccepted, UploadZipResponse{JobID: jobID})
}

func (h *Handler) extractZipJob(tmpPath string, zipSize int64, folderID int64, userID int64, mode string, jobID string) {
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	ctx := context.Background()

	f, err := os.Open(tmpPath)
	if err != nil {
		h.jobs.update(jobID, func(j *ZipJob) {
			now := time.Now()
			j.Status = ZipJobError
			j.Error = "cannot open temp zip"
			j.FinishedAt = &now
		})
		return
	}
	defer f.Close()

	zr, err := zip.NewReader(f, zipSize)
	if err != nil {
		h.jobs.update(jobID, func(j *ZipJob) {
			now := time.Now()
			j.Status = ZipJobError
			j.Error = "invalid zip"
			j.FinishedAt = &now
		})
		return
	}

	h.jobs.update(jobID, func(j *ZipJob) {
		j.Status = ZipJobExtracting
		j.Error = ""
		j.DoneBytes = 0
		j.DoneEntries = 0
		j.FoldersCreated = 0
		j.FilesUploaded = 0
	})

	// Cache: relative dir path -> folderID.
	pathToFolderID := map[string]int64{"": folderID}
	// Cache: parent folderID -> (child name -> id)
	childrenCache := map[int64]map[string]int64{}

	getChildren := func(parentID int64) (map[string]int64, error) {
		if m, ok := childrenCache[parentID]; ok {
			return m, nil
		}
		allowed, err := h.acl.CanEditFolder(ctx, parentID, userID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, errors.New("forbidden")
		}
		kids, err := h.folderRepo.ListChildFolders(ctx, parentID)
		if err != nil {
			return nil, err
		}
		m := make(map[string]int64, len(kids))
		for _, f := range kids {
			m[f.Name] = f.ID
		}
		childrenCache[parentID] = m
		return m, nil
	}

	ensureDir := func(relDir string) (int64, error) {
		relDir = strings.TrimSpace(relDir)
		if relDir == "" || relDir == "." {
			return folderID, nil
		}
		if id, ok := pathToFolderID[relDir]; ok {
			return id, nil
		}

		parts := strings.Split(relDir, "/")
		curID := folderID
		curPath := ""
		for _, seg := range parts {
			seg = strings.TrimSpace(seg)
			if seg == "" || seg == "." || seg == ".." {
				return 0, errors.New("invalid path")
			}
			if curPath == "" {
				curPath = seg
			} else {
				curPath = curPath + "/" + seg
			}

			if existingID, ok := pathToFolderID[curPath]; ok {
				curID = existingID
				continue
			}

			kids, err := getChildren(curID)
			if err != nil {
				return 0, err
			}
			if existingID, ok := kids[seg]; ok {
				pathToFolderID[curPath] = existingID
				curID = existingID
				continue
			}

			pid := curID
			newID, err := h.folderSvc.Create(ctx, &pid, seg, userID)
			if err != nil {
				delete(childrenCache, curID)
				kids2, err2 := getChildren(curID)
				if err2 == nil {
					if existingID, ok := kids2[seg]; ok {
						pathToFolderID[curPath] = existingID
						curID = existingID
						continue
					}
				}
				return 0, err
			}
			h.jobs.update(jobID, func(j *ZipJob) {
				j.FoldersCreated++
			})
			kids[seg] = newID
			pathToFolderID[curPath] = newID
			curID = newID
		}
		return curID, nil
	}

	var doneBytes int64
	var doneEntries int

	for _, zf := range zr.File {
		// Validate entry count.
		doneEntries++
		if doneEntries > h.maxEntries {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "zip has too many entries"
				j.FinishedAt = &now
			})
			return
		}

		name := strings.ReplaceAll(zf.Name, "\\", "/")
		name = strings.TrimLeft(name, "/")
		name = strings.TrimPrefix(name, "./")
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if strings.Contains(name, ":") {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "invalid zip path"
				j.FinishedAt = &now
			})
			return
		}

		clean := path.Clean(name)
		if clean == "." || clean == "" {
			continue
		}
		if clean == ".." || strings.HasPrefix(clean, "../") {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "invalid zip path"
				j.FinishedAt = &now
			})
			return
		}

		isDir := zf.FileInfo().IsDir() || strings.HasSuffix(clean, "/")
		if isDir {
			_, err := ensureDir(strings.TrimSuffix(clean, "/"))
			if err != nil {
				h.jobs.update(jobID, func(j *ZipJob) {
					now := time.Now()
					j.Status = ZipJobError
					j.Error = err.Error()
					j.FinishedAt = &now
				})
				return
			}
			h.jobs.update(jobID, func(j *ZipJob) {
				j.DoneEntries = doneEntries
			})
			continue
		}

		uncompressed := int64(zf.UncompressedSize64)
		if h.maxUnpackedBytes > 0 && uncompressed > h.maxUnpackedBytes {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "zip entry too large"
				j.FinishedAt = &now
			})
			return
		}
		if h.maxUnpackedBytes > 0 && doneBytes+uncompressed > h.maxUnpackedBytes {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "zip contents too large"
				j.FinishedAt = &now
			})
			return
		}

		dir := path.Dir(clean)
		if dir == "." {
			dir = ""
		}
		parentID, err := ensureDir(dir)
		if err != nil {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = err.Error()
				j.FinishedAt = &now
			})
			return
		}

		base := path.Base(clean)
		if base == "" || base == "." || base == ".." {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "invalid zip entry name"
				j.FinishedAt = &now
			})
			return
		}

		r, err := zf.Open()
		if err != nil {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "cannot read zip entry"
				j.FinishedAt = &now
			})
			return
		}
		content, rerr := io.ReadAll(io.LimitReader(r, uncompressed+1))
		_ = r.Close()
		if rerr != nil {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "cannot read zip entry"
				j.FinishedAt = &now
			})
			return
		}
		if int64(len(content)) != uncompressed {
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = "zip entry size mismatch"
				j.FinishedAt = &now
			})
			return
		}

		_, _, uerr := h.fileSvc.UploadWithConflict(ctx, parentID, base, "", content, userID, mode)
		if uerr != nil {
			msg := uerr.Error()
			if errors.Is(uerr, files.ErrNameConflict) {
				msg = "name conflict"
			}
			h.jobs.update(jobID, func(j *ZipJob) {
				now := time.Now()
				j.Status = ZipJobError
				j.Error = msg
				j.FinishedAt = &now
			})
			return
		}

		doneBytes += uncompressed
		h.jobs.update(jobID, func(j *ZipJob) {
			j.FilesUploaded++
			j.DoneBytes = doneBytes
			j.DoneEntries = doneEntries
		})
	}

	h.jobs.update(jobID, func(j *ZipJob) {
		now := time.Now()
		j.Status = ZipJobDone
		j.DoneBytes = doneBytes
		j.DoneEntries = doneEntries
		j.FinishedAt = &now
	})
}
