package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func officeExtFromMime(mime string) string {
	m := strings.ToLower(strings.TrimSpace(mime))
	switch m {
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return ".docx"
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return ".xlsx"
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return ".pptx"
	case "application/msword":
		return ".doc"
	case "application/vnd.ms-excel":
		return ".xls"
	case "application/vnd.ms-powerpoint":
		return ".ppt"
	default:
		return ""
	}
}

func findSofficePath() (string, error) {
	if v := strings.TrimSpace(os.Getenv("SOFFICE_PATH")); v != "" {
		return v, nil
	}
	if p, err := exec.LookPath("soffice"); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("soffice.exe"); err == nil {
		return p, nil
	}
	return "", errors.New("LibreOffice not found (set SOFFICE_PATH or install soffice)")
}

func ConvertOfficeToPDF(ctx context.Context, meta FileMeta, content []byte) ([]byte, error) {
	// If already a PDF, return as-is.
	if strings.Contains(strings.ToLower(meta.MimeType), "pdf") {
		return content, nil
	}

	soffice, err := findSofficePath()
	if err != nil {
		return nil, err
	}

	ext := strings.ToLower(filepath.Ext(meta.Name))
	if ext == "" {
		ext = officeExtFromMime(meta.MimeType)
	}
	if ext == "" {
		// Let LibreOffice try anyway with a generic name.
		ext = ".bin"
	}

	h := sha256.Sum256(content)
	base := hex.EncodeToString(h[:])

	root := filepath.Join(os.TempDir(), "windows-explorer-preview")
	_ = os.MkdirAll(root, 0o755)

	workDir := filepath.Join(root, base)
	// If a cached PDF exists, reuse it.
	cached := filepath.Join(workDir, "input.pdf")
	if b, err := os.ReadFile(cached); err == nil && len(b) > 0 {
		return b, nil
	}

	// Fresh conversion.
	_ = os.MkdirAll(workDir, 0o755)
	inPath := filepath.Join(workDir, "input"+ext)
	outPath := cached

	if err := os.WriteFile(inPath, content, 0o600); err != nil {
		return nil, err
	}

	// LibreOffice can be slow; use a bounded timeout.
	cctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		cctx,
		soffice,
		"--headless",
		"--nologo",
		"--nolockcheck",
		"--norestore",
		"--invisible",
		"--convert-to",
		"pdf",
		"--outdir",
		workDir,
		inPath,
	)
	// Avoid inheriting user HOME configs on some systems.
	cmd.Env = append(os.Environ(), "HOME="+workDir, "USERPROFILE="+workDir)

	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(inPath)
		return nil, errors.New("convert failed: " + strings.TrimSpace(string(out)))
	}

	pdf, err := os.ReadFile(outPath)
	if err != nil {
		_ = os.Remove(inPath)
		return nil, err
	}
	if len(pdf) == 0 {
		_ = os.Remove(inPath)
		return nil, errors.New("convert produced empty pdf")
	}

	// Best-effort cleanup of input, keep cached pdf.
	_ = os.Remove(inPath)
	return pdf, nil
}
