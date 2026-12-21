package questions

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/image/draw"

	"pkbm-cbt/backend/internal/config"
	"pkbm-cbt/backend/internal/httpx"
)

type MediaHandler struct {
	cfg config.Config
}

func NewMediaHandler(cfg config.Config) *MediaHandler {
	return &MediaHandler{cfg: cfg}
}

func (h *MediaHandler) Upload(w http.ResponseWriter, r *http.Request) {
	maxBytes := h.cfg.MaxUploadMB * 1024 * 1024
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1024*512)

	if err := r.ParseMultipartForm(maxBytes); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FILE_TOO_LARGE", fmt.Sprintf("Ukuran gambar maksimal %d MB", h.cfg.MaxUploadMB))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "Field file gambar wajib diisi")
		return
	}
	defer file.Close()

	if header.Size > maxBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", fmt.Sprintf("Ukuran gambar maksimal %d MB", h.cfg.MaxUploadMB))
		return
	}

	raw, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || int64(len(raw)) > maxBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", fmt.Sprintf("Ukuran gambar maksimal %d MB", h.cfg.MaxUploadMB))
		return
	}

	srcImg, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "INVALID_IMAGE", "Format file harus berupa gambar valid (JPEG, PNG, atau GIF)")
		return
	}

	dstImg := resizeIfNeeded(srcImg, 1200)

	now := time.Now().UTC()
	relDir := filepath.ToSlash(filepath.Join("questions", now.Format("2006"), now.Format("01")))
	fileName := uuid.NewString() + ".jpg"
	relPath := relDir + "/" + fileName

	absDir := filepath.Join(h.cfg.MediaRoot, filepath.FromSlash(relDir))
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyiapkan folder media")
		return
	}

	absFile := filepath.Join(absDir, fileName)
	outFile, err := os.Create(absFile)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan file gambar")
		return
	}
	defer outFile.Close()

	if err := jpeg.Encode(outFile, dstImg, &jpeg.Options{Quality: 82}); err != nil {
		_ = os.Remove(absFile)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengompresi gambar")
		return
	}

	httpx.JSON(w, http.StatusCreated, map[string]string{
		"media_path": relPath,
		"media_url":  "/api/v1/media/" + relPath,
	})
}

func (h *MediaHandler) Serve(w http.ResponseWriter, r *http.Request) {
	rawPath := chi.URLParam(r, "*")
	cleanRel := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(rawPath, "/")))
	if cleanRel == "." || cleanRel == "" || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_PATH", "Path media tidak valid")
		return
	}

	rootAbs, err := filepath.Abs(h.cfg.MediaRoot)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Konfigurasi media tidak valid")
		return
	}
	targetAbs := filepath.Join(rootAbs, cleanRel)
	if !strings.HasPrefix(targetAbs, rootAbs+string(filepath.Separator)) {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Akses path ditolak")
		return
	}

	info, err := os.Stat(targetAbs)
	if err != nil || info.IsDir() {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Media tidak ditemukan")
		return
	}

	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, targetAbs)
}

func resizeIfNeeded(src image.Image, maxWidth int) image.Image {
	b := src.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= maxWidth || w == 0 || h == 0 {
		return src
	}
	newW := maxWidth
	newH := (h * newW) / w
	if newH < 1 {
		newH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}
