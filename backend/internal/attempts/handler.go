package attempts

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/auth"
	"pkbm-cbt/backend/internal/config"
	"pkbm-cbt/backend/internal/httpx"
)

type Handler struct {
	pool *pgxpool.Pool
	cfg  config.Config
}

func NewHandler(pool *pgxpool.Pool, cfg config.Config) *Handler {
	return &Handler{pool: pool, cfg: cfg}
}

type startAttemptRequest struct {
	Token          string `json:"token" validate:"omitempty,max=64"`
	ClientPlatform string `json:"client_platform" validate:"omitempty,max=32"`
}

type SavedAnswer struct {
	QuestionID     uuid.UUID `json:"question_id"`
	SelectedOption *string   `json:"selected_option"`
	IsFlagged      bool      `json:"is_flagged"`
}

func (h *Handler) StartAttempt(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok || u.Program == nil {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Peserta tidak valid")
		return
	}

	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var req startAttemptRequest
	if r.Body != nil && r.ContentLength != 0 {
		if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
			httpx.WriteValidationError(w, fields, err)
			return
		}
	}

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback(ctx)

	var examTitle, examProgram, examStatus string
	var durationMin int
	var openAt, closeAt time.Time
	var tokenHash *string
	var shuffleQ, shuffleO, reqBrowser bool
	err = tx.QueryRow(ctx, `
		SELECT title, program::text, status::text, duration_minutes, open_at, close_at,
		       token_hash, shuffle_questions, shuffle_options, requires_exam_browser
		FROM exams
		WHERE id = $1
		FOR SHARE
	`, examID).Scan(
		&examTitle, &examProgram, &examStatus, &durationMin, &openAt, &closeAt,
		&tokenHash, &shuffleQ, &shuffleO, &reqBrowser,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ujian")
		return
	}

	if examProgram != *u.Program {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Ujian ini bukan untuk paket kesetaraan Anda")
		return
	}

	if reqBrowser && !auth.VerifyExamBrowserHeaders(r, h.cfg.ExamBrowserSecret) {
		httpx.WriteError(w, http.StatusForbidden, "BROWSER_REQUIRED", "Ujian ini wajib dibuka menggunakan Browser Ujian Desktop")
		return
	}

	now := time.Now().UTC()
	if examStatus != "published" || now.Before(openAt) || now.After(closeAt) {
		httpx.WriteError(w, http.StatusForbidden, "EXAM_NOT_OPEN", "Ujian belum dibuka atau sudah ditutup")
		return
	}

	var attemptID uuid.UUID
	var attemptStatus string
	var shuffleSeed int64
	var startedAt, expiresAt time.Time

	err = tx.QueryRow(ctx, `
		SELECT id, status::text, shuffle_seed, started_at, expires_at
		FROM exam_attempts
		WHERE exam_id = $1 AND student_id = $2
		FOR UPDATE
	`, examID, u.ID).Scan(&attemptID, &attemptStatus, &shuffleSeed, &startedAt, &expiresAt)

	if err == nil {
		if attemptStatus == "in_progress" && !now.Before(expiresAt) {
			if _, _, err := finalizeAttemptTx(ctx, tx, attemptID, true); err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memfinalisasi attempt kedaluwarsa")
				return
			}
			_ = tx.Commit(ctx)
			httpx.WriteError(w, http.StatusConflict, "ATTEMPT_ALREADY_SUBMITTED", "Waktu ujian untuk attempt ini sudah berakhir")
			return
		}
		if attemptStatus != "in_progress" {
			httpx.WriteError(w, http.StatusConflict, "ATTEMPT_ALREADY_SUBMITTED", "Anda sudah menyelesaikan ujian ini")
			return
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		if tokenHash != nil && !auth.VerifyPassword(*tokenHash, strings.TrimSpace(req.Token)) {
			httpx.WriteError(w, http.StatusForbidden, "TOKEN_INVALID", "Token ujian tidak valid")
			return
		}

		var maxScore float64
		var qCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(SUM(points_snapshot), 0)::float8
			FROM exam_questions
			WHERE exam_id = $1
		`, examID).Scan(&qCount, &maxScore); err != nil || qCount == 0 {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "NO_QUESTIONS", "Ujian belum memiliki daftar soal")
			return
		}

		shuffleSeed = generatePositiveSeed()
		startedAt = now
		expiresAt = startedAt.Add(time.Duration(durationMin) * time.Minute)
		platform := strings.TrimSpace(req.ClientPlatform)
		if platform == "" {
			platform = "desktop_web"
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO exam_attempts (exam_id, student_id, shuffle_seed, started_at, expires_at, status, client_platform, max_score)
			VALUES ($1, $2, $3, $4, $5, 'in_progress', $6, $7)
			ON CONFLICT (exam_id, student_id) DO NOTHING
			RETURNING id
		`, examID, u.ID, shuffleSeed, startedAt, expiresAt, platform, maxScore).Scan(&attemptID)
		if errors.Is(err, pgx.ErrNoRows) {
			// Concurrent request created the attempt; lock and inspect it.
			err = tx.QueryRow(ctx, `
				SELECT id, status::text, shuffle_seed, started_at, expires_at
				FROM exam_attempts
				WHERE exam_id = $1 AND student_id = $2
				FOR UPDATE
			`, examID, u.ID).Scan(&attemptID, &attemptStatus, &shuffleSeed, &startedAt, &expiresAt)
			if err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca attempt")
				return
			}
			if attemptStatus != "in_progress" {
				httpx.WriteError(w, http.StatusConflict, "ATTEMPT_ALREADY_SUBMITTED", "Anda sudah menyelesaikan ujian ini")
				return
			}
		} else if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membuat sesi attempt")
			return
		} else {
			_, _ = tx.Exec(ctx, `
				INSERT INTO exam_events (attempt_id, event_type, metadata_json)
				VALUES ($1, 'started', $2::jsonb)
			`, attemptID, mustJSON(map[string]string{"client_platform": platform}))
		}
	} else {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memeriksa sesi ujian")
		return
	}

	questionsPayload, savedAnswers, err := loadShuffledAttemptData(ctx, tx, examID, attemptID, shuffleSeed, shuffleQ, shuffleO)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat soal ujian")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyelesaikan transaksi start")
		return
	}

	remaining := remainingSeconds(now, expiresAt)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"attempt_id":    attemptID,
		"exam_title":    examTitle,
		"status":        "in_progress",
		"server_now":    now,
		"expires_at":    expiresAt,
		"remaining_sec": remaining,
		"questions":     questionsPayload,
		"saved_answers": savedAnswers,
	})
}

func (h *Handler) GetAttempt(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID attempt tidak valid")
		return
	}

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback(ctx)

	var examID, studentID uuid.UUID
	var examTitle, status string
	var shuffleSeed int64
	var expiresAt time.Time
	var submittedAt *time.Time
	var shuffleQ, shuffleO, reqBrowser, showImm bool
	var pubAt *time.Time
	var scoreTotal *float64
	var maxScore float64

	err = tx.QueryRow(ctx, `
		SELECT ea.exam_id, ea.student_id, e.title, ea.status::text, ea.shuffle_seed,
		       ea.expires_at, ea.submitted_at, e.shuffle_questions, e.shuffle_options,
		       e.requires_exam_browser, e.show_result_immediately, e.results_published_at,
		       ea.score_total::float8, ea.max_score::float8
		FROM exam_attempts ea
		JOIN exams e ON e.id = ea.exam_id
		WHERE ea.id = $1
		FOR UPDATE OF ea
	`, attemptID).Scan(
		&examID, &studentID, &examTitle, &status, &shuffleSeed,
		&expiresAt, &submittedAt, &shuffleQ, &shuffleO,
		&reqBrowser, &showImm, &pubAt, &scoreTotal, &maxScore,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat attempt")
		return
	}
	if studentID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Attempt ini bukan milik Anda")
		return
	}
	if reqBrowser && !auth.VerifyExamBrowserHeaders(r, h.cfg.ExamBrowserSecret) {
		httpx.WriteError(w, http.StatusForbidden, "BROWSER_REQUIRED", "Ujian ini wajib dibuka menggunakan Browser Ujian Desktop")
		return
	}

	now := time.Now().UTC()
	if status == "in_progress" && !now.Before(expiresAt) {
		subAt, sc, err := finalizeAttemptTx(ctx, tx, attemptID, true)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memfinalisasi attempt kedaluwarsa")
			return
		}
		status = "graded"
		submittedAt = &subAt
		scoreTotal = &sc
	}

	if status != "in_progress" {
		if err := tx.Commit(ctx); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyelesaikan transaksi")
			return
		}
		resultsPub := showImm || pubAt != nil
		var visibleScore *float64
		if resultsPub {
			visibleScore = scoreTotal
		}
		httpx.JSON(w, http.StatusOK, map[string]any{
			"attempt_id":        attemptID,
			"exam_title":        examTitle,
			"status":            status,
			"server_now":        now,
			"expires_at":        expiresAt,
			"submitted_at":      submittedAt,
			"remaining_sec":     0,
			"results_published": resultsPub,
			"score_total":       visibleScore,
			"max_score":         maxScore,
		})
		return
	}

	questionsPayload, savedAnswers, err := loadShuffledAttemptData(ctx, tx, examID, attemptID, shuffleSeed, shuffleQ, shuffleO)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat soal ujian")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyelesaikan transaksi")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"attempt_id":    attemptID,
		"exam_title":    examTitle,
		"status":        status,
		"server_now":    now,
		"expires_at":    expiresAt,
		"remaining_sec": remainingSeconds(now, expiresAt),
		"questions":     questionsPayload,
		"saved_answers": savedAnswers,
	})
}

type upsertAnswerRequest struct {
	QuestionID      uuid.UUID  `json:"question_id" validate:"required"`
	SelectedOption  *string    `json:"selected_option" validate:"omitempty,max=8"`
	IsFlagged       bool       `json:"is_flagged"`
	ClientUpdatedAt *time.Time `json:"client_updated_at"`
}

func (h *Handler) UpsertAnswer(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID attempt tidak valid")
		return
	}

	var req upsertAnswerRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	ctx := r.Context()
	var examID, studentID uuid.UUID
	var status string
	var expiresAt time.Time
	var reqBrowser bool
	err = h.pool.QueryRow(ctx, `
		SELECT ea.exam_id, ea.student_id, ea.status::text, ea.expires_at, e.requires_exam_browser
		FROM exam_attempts ea
		JOIN exams e ON e.id = ea.exam_id
		WHERE ea.id = $1
	`, attemptID).Scan(&examID, &studentID, &status, &expiresAt, &reqBrowser)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memeriksa attempt")
		return
	}
	if studentID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Attempt ini bukan milik Anda")
		return
	}
	if reqBrowser && !auth.VerifyExamBrowserHeaders(r, h.cfg.ExamBrowserSecret) {
		httpx.WriteError(w, http.StatusForbidden, "BROWSER_REQUIRED", "Ujian ini wajib dibuka menggunakan Browser Ujian Desktop")
		return
	}

	now := time.Now().UTC()
	if status != "in_progress" || !now.Before(expiresAt) {
		httpx.WriteError(w, http.StatusConflict, "ATTEMPT_LOCKED", "Attempt sudah selesai atau waktu ujian telah habis")
		return
	}

	// Verify question belongs to this exam and selected_option is valid if provided.
	var optsRaw []byte
	err = h.pool.QueryRow(ctx, `
		SELECT options_snapshot_json
		FROM exam_questions
		WHERE exam_id = $1 AND question_id = $2
	`, examID, req.QuestionID).Scan(&optsRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "INVALID_QUESTION", "Soal tidak terdaftar pada ujian ini")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memvalidasi soal")
		return
	}

	var selOpt *string
	if req.SelectedOption != nil && strings.TrimSpace(*req.SelectedOption) != "" {
		val := strings.TrimSpace(*req.SelectedOption)
		var opts []OptionPayload
		_ = json.Unmarshal(optsRaw, &opts)
		valid := false
		for _, o := range opts {
			if o.Key == val {
				valid = true
				break
			}
		}
		if !valid {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "INVALID_OPTION", "Opsi jawaban tidak valid")
			return
		}
		selOpt = &val
	}

	_, err = h.pool.Exec(ctx, `
		INSERT INTO attempt_answers (attempt_id, question_id, selected_option, is_flagged, client_updated_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (attempt_id, question_id)
		DO UPDATE SET
			selected_option = EXCLUDED.selected_option,
			is_flagged = EXCLUDED.is_flagged,
			client_updated_at = EXCLUDED.client_updated_at,
			updated_at = NOW()
	`, attemptID, req.QuestionID, selOpt, req.IsFlagged, req.ClientUpdatedAt)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan jawaban")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"saved":                true,
		"server_remaining_sec": remainingSeconds(now, expiresAt),
	})
}

type recordEventRequest struct {
	EventType string         `json:"event_type" validate:"required,oneof=heartbeat window_blur window_minimize network_offline network_online"`
	Metadata  map[string]any `json:"metadata"`
}

func (h *Handler) RecordEvent(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID attempt tidak valid")
		return
	}

	var req recordEventRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback(ctx)

	var studentID uuid.UUID
	var status string
	var violationCount int
	err = tx.QueryRow(ctx, `
		SELECT student_id, status::text, violation_count
		FROM exam_attempts
		WHERE id = $1
		FOR UPDATE
	`, attemptID).Scan(&studentID, &status, &violationCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat attempt")
		return
	}
	if studentID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Attempt ini bukan milik Anda")
		return
	}

	var metaJSON []byte
	if req.Metadata != nil {
		metaJSON, _ = json.Marshal(req.Metadata)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO exam_events (attempt_id, event_type, metadata_json)
		VALUES ($1, $2, $3::jsonb)
	`, attemptID, req.EventType, nullableJSON(metaJSON))
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mencatat event ujian")
		return
	}

	warning := false
	if status == "in_progress" && (req.EventType == "window_blur" || req.EventType == "window_minimize") {
		warning = true
		err = tx.QueryRow(ctx, `
			UPDATE exam_attempts
			SET violation_count = violation_count + 1
			WHERE id = $1
			RETURNING violation_count
		`, attemptID).Scan(&violationCount)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui counter pelanggaran")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan event ujian")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"recorded":        true,
		"violation_count": violationCount,
		"warning":         warning,
	})
}

func (h *Handler) SubmitAttempt(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID attempt tidak valid")
		return
	}

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memulai transaksi submit")
		return
	}
	defer tx.Rollback(ctx)

	var studentID uuid.UUID
	var status string
	var expiresAt time.Time
	var submittedAt *time.Time
	var scoreTotal *float64
	var maxScore float64
	var reqBrowser, showImm bool
	var pubAt *time.Time

	err = tx.QueryRow(ctx, `
		SELECT ea.student_id, ea.status::text, ea.expires_at, ea.submitted_at,
		       ea.score_total::float8, ea.max_score::float8,
		       e.requires_exam_browser, e.show_result_immediately, e.results_published_at
		FROM exam_attempts ea
		JOIN exams e ON e.id = ea.exam_id
		WHERE ea.id = $1
		FOR UPDATE OF ea
	`, attemptID).Scan(
		&studentID, &status, &expiresAt, &submittedAt,
		&scoreTotal, &maxScore, &reqBrowser, &showImm, &pubAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat attempt")
		return
	}
	if studentID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Attempt ini bukan milik Anda")
		return
	}
	if reqBrowser && !auth.VerifyExamBrowserHeaders(r, h.cfg.ExamBrowserSecret) {
		httpx.WriteError(w, http.StatusForbidden, "BROWSER_REQUIRED", "Ujian ini wajib dibuka menggunakan Browser Ujian Desktop")
		return
	}

	if status == "in_progress" {
		isAuto := !time.Now().UTC().Before(expiresAt)
		subAt, sc, err := finalizeAttemptTx(ctx, tx, attemptID, isAuto)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memfinalisasi nilai ujian")
			return
		}
		status = "graded"
		submittedAt = &subAt
		scoreTotal = &sc
	}

	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan hasil ujian")
		return
	}

	resultsPublished := showImm || pubAt != nil
	var visibleScore *float64
	if resultsPublished {
		visibleScore = scoreTotal
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"attempt_id":        attemptID,
		"status":            status,
		"submitted_at":      submittedAt,
		"results_published": resultsPublished,
		"score_total":       visibleScore,
		"max_score":         maxScore,
	})
}

func (h *Handler) StudentResult(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID attempt tidak valid")
		return
	}

	var studentID uuid.UUID
	var examTitle, examCode, subject, status string
	var submittedAt *time.Time
	var scoreTotal *float64
	var maxScore float64
	var showImm bool
	var pubAt *time.Time

	err = h.pool.QueryRow(r.Context(), `
		SELECT ea.student_id, e.title, e.code, e.subject, ea.status::text,
		       ea.submitted_at, ea.score_total::float8, ea.max_score::float8,
		       e.show_result_immediately, e.results_published_at
		FROM exam_attempts ea
		JOIN exams e ON e.id = ea.exam_id
		WHERE ea.id = $1
	`, attemptID).Scan(
		&studentID, &examTitle, &examCode, &subject, &status,
		&submittedAt, &scoreTotal, &maxScore, &showImm, &pubAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat hasil ujian")
		return
	}
	if studentID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Attempt ini bukan milik Anda")
		return
	}
	if status == "in_progress" {
		httpx.WriteError(w, http.StatusConflict, "ATTEMPT_IN_PROGRESS", "Ujian masih berlangsung")
		return
	}

	resultsPublished := showImm || pubAt != nil
	var visibleScore *float64
	if resultsPublished {
		visibleScore = scoreTotal
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"attempt_id":        attemptID,
		"exam_code":         examCode,
		"exam_title":        examTitle,
		"subject":           subject,
		"status":            status,
		"submitted_at":      submittedAt,
		"results_published": resultsPublished,
		"score_total":       visibleScore,
		"max_score":         maxScore,
	})
}

func finalizeAttemptTx(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, isAuto bool) (time.Time, float64, error) {
	var scoreTotal float64
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(eq.points_snapshot), 0)::float8
		FROM exam_attempts ea
		JOIN attempt_answers aa ON aa.attempt_id = ea.id
		JOIN exam_questions eq ON eq.exam_id = ea.exam_id AND eq.question_id = aa.question_id
		WHERE ea.id = $1
		  AND aa.selected_option = eq.correct_option_snapshot
	`, attemptID).Scan(&scoreTotal)
	if err != nil {
		return time.Time{}, 0, err
	}

	var submittedAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE exam_attempts
		SET status = 'graded',
		    submitted_at = LEAST(NOW(), expires_at),
		    score_total = $2
		WHERE id = $1
		RETURNING submitted_at
	`, attemptID, scoreTotal).Scan(&submittedAt)
	if err != nil {
		return time.Time{}, 0, err
	}

	evType := "manual_submitted"
	if isAuto {
		evType = "auto_submitted"
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO exam_events (attempt_id, event_type)
		VALUES ($1, $2)
	`, attemptID, evType)
	if err != nil {
		return time.Time{}, 0, err
	}

	return submittedAt, scoreTotal, nil
}

func loadShuffledAttemptData(ctx context.Context, tx pgx.Tx, examID, attemptID uuid.UUID, seed int64, shuffleQ, shuffleO bool) ([]StudentQuestion, []SavedAnswer, error) {
	rows, err := tx.Query(ctx, `
		SELECT question_id, order_no, prompt_snapshot, media_path_snapshot, options_snapshot_json, points_snapshot::float8
		FROM exam_questions
		WHERE exam_id = $1
		ORDER BY order_no ASC
	`, examID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	rawQuestions := make([]StudentQuestion, 0)
	for rows.Next() {
		var sq StudentQuestion
		var mediaPath *string
		var optsRaw []byte
		if err := rows.Scan(&sq.QuestionID, &sq.OrderNo, &sq.Prompt, &mediaPath, &optsRaw, &sq.Points); err != nil {
			return nil, nil, err
		}
		if mediaPath != nil && *mediaPath != "" {
			u := "/api/v1/media/" + strings.TrimPrefix(*mediaPath, "/")
			sq.MediaURL = &u
		}
		if err := json.Unmarshal(optsRaw, &sq.Options); err != nil {
			return nil, nil, err
		}
		rawQuestions = append(rawQuestions, sq)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	shuffled := ShuffleQuestionsAndOptions(seed, rawQuestions, shuffleQ, shuffleO)

	ansRows, err := tx.Query(ctx, `
		SELECT question_id, selected_option, is_flagged
		FROM attempt_answers
		WHERE attempt_id = $1
	`, attemptID)
	if err != nil {
		return nil, nil, err
	}
	defer ansRows.Close()

	saved := make([]SavedAnswer, 0)
	for ansRows.Next() {
		var a SavedAnswer
		if err := ansRows.Scan(&a.QuestionID, &a.SelectedOption, &a.IsFlagged); err != nil {
			return nil, nil, err
		}
		saved = append(saved, a)
	}

	return shuffled, saved, nil
}

func remainingSeconds(now, expiresAt time.Time) int {
	sec := int(math.Floor(expiresAt.Sub(now).Seconds()))
	if sec < 0 {
		return 0
	}
	return sec
}

func generatePositiveSeed() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	v := int64(binary.BigEndian.Uint64(b[:]) & 0x7fffffffffffffff)
	if v == 0 {
		return 1
	}
	return v
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func nullableJSON(b []byte) *string {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	return &s
}
