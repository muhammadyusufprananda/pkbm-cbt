package results

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/httpx"
)

type Handler struct {
	pool *pgxpool.Pool
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

func (h *Handler) PublishResults(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var publishedAt time.Time
	err = h.pool.QueryRow(r.Context(), `
		UPDATE exams
		SET results_published_at = COALESCE(results_published_at, NOW()),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING results_published_at
	`, examID).Scan(&publishedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mempublikasikan hasil ujian")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"exam_id":              examID,
		"results_published_at": publishedAt,
	})
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var code string
	err = h.pool.QueryRow(r.Context(), `SELECT code FROM exams WHERE id = $1`, examID).Scan(&code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ujian")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT u.identifier, u.full_name, u.program::text, COALESCE(u.rombel, ''),
		       ea.status::text, ea.started_at, ea.submitted_at,
		       ea.violation_count, ea.score_total::float8, ea.max_score::float8
		FROM exam_attempts ea
		JOIN users u ON u.id = ea.student_id
		WHERE ea.exam_id = $1
		ORDER BY u.rombel NULLS LAST, u.full_name ASC
	`, examID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengekspor hasil ujian")
		return
	}
	defer rows.Close()

	safeCode := strings.ReplaceAll(strings.ToLower(code), " ", "_")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="rekap-%s.csv"`, safeCode))

	// Write UTF-8 BOM for clean Excel compatibility.
	_, _ = w.Write([]byte("\xef\xbb\xbf"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"identifier", "full_name", "program", "rombel",
		"status", "started_at", "submitted_at", "violation_count",
		"score_total", "max_score",
	})

	for rows.Next() {
		var ident, name, prog, rombel, status string
		var startedAt time.Time
		var submittedAt *time.Time
		var violations int
		var scoreTotal *float64
		var maxScore float64
		if err := rows.Scan(&ident, &name, &prog, &rombel, &status, &startedAt, &submittedAt, &violations, &scoreTotal, &maxScore); err != nil {
			continue
		}
		subStr := ""
		if submittedAt != nil {
			subStr = submittedAt.UTC().Format(time.RFC3339)
		}
		scoreStr := ""
		if scoreTotal != nil {
			scoreStr = fmt.Sprintf("%.2f", *scoreTotal)
		}
		_ = cw.Write([]string{
			ident,
			name,
			prog,
			rombel,
			status,
			startedAt.UTC().Format(time.RFC3339),
			subStr,
			fmt.Sprintf("%d", violations),
			scoreStr,
			fmt.Sprintf("%.2f", maxScore),
		})
	}
	cw.Flush()
}
