package exams

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/auth"
	"pkbm-cbt/backend/internal/httpx"
	"pkbm-cbt/backend/internal/questions"
)

type Handler struct {
	pool *pgxpool.Pool
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

type ExamItem struct {
	ID                    uuid.UUID  `json:"id"`
	Code                  string     `json:"code"`
	Title                 string     `json:"title"`
	Program               string     `json:"program"`
	Subject               string     `json:"subject"`
	DurationMinutes       int        `json:"duration_minutes"`
	OpenAt                time.Time  `json:"open_at"`
	CloseAt               time.Time  `json:"close_at"`
	HasToken              bool       `json:"has_token"`
	ShuffleQuestions      bool       `json:"shuffle_questions"`
	ShuffleOptions        bool       `json:"shuffle_options"`
	RequiresExamBrowser   bool       `json:"requires_exam_browser"`
	ShowResultImmediately bool       `json:"show_result_immediately"`
	ResultsPublishedAt    *time.Time `json:"results_published_at"`
	Status                string     `json:"status"`
	QuestionCount         int        `json:"question_count"`
	AttemptCount          int        `json:"attempt_count"`
	CreatedBy             uuid.UUID  `json:"created_by"`
	CreatedAt             time.Time  `json:"created_at"`
}

func (h *Handler) DashboardSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var stuTotal, stuA, stuB, stuC int
	if err := h.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE role = 'student' AND is_active = TRUE),
			COUNT(*) FILTER (WHERE role = 'student' AND is_active = TRUE AND program = 'A'),
			COUNT(*) FILTER (WHERE role = 'student' AND is_active = TRUE AND program = 'B'),
			COUNT(*) FILTER (WHERE role = 'student' AND is_active = TRUE AND program = 'C')
		FROM users
	`).Scan(&stuTotal, &stuA, &stuB, &stuC); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ringkasan peserta")
		return
	}

	var qTotal, qA, qB, qC int
	if err := h.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE is_archived = FALSE),
			COUNT(*) FILTER (WHERE is_archived = FALSE AND program = 'A'),
			COUNT(*) FILTER (WHERE is_archived = FALSE AND program = 'B'),
			COUNT(*) FILTER (WHERE is_archived = FALSE AND program = 'C')
		FROM questions
	`).Scan(&qTotal, &qA, &qB, &qC); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ringkasan bank soal")
		return
	}

	var exTotal, exActive, exUpcoming, exClosed int
	if err := h.pool.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'published' AND open_at <= NOW() AND close_at >= NOW()),
			COUNT(*) FILTER (WHERE status = 'published' AND open_at > NOW()),
			COUNT(*) FILTER (WHERE status = 'closed' OR (status = 'published' AND close_at < NOW()))
		FROM exams
	`).Scan(&exTotal, &exActive, &exUpcoming, &exClosed); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ringkasan ujian")
		return
	}

	var totalViolations, affectedAttempts int
	if err := h.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(violation_count), 0), COUNT(*) FILTER (WHERE violation_count > 0)
		FROM exam_attempts
	`).Scan(&totalViolations, &affectedAttempts); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat ringkasan pelanggaran")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"students": map[string]int{"total": stuTotal, "A": stuA, "B": stuB, "C": stuC},
		"questions": map[string]int{"total": qTotal, "A": qA, "B": qB, "C": qC},
		"exams":     map[string]int{"total": exTotal, "active": exActive, "upcoming": exUpcoming, "closed": exClosed},
		"violations": map[string]int{"total_events": totalViolations, "affected_attempts": affectedAttempts},
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	program := strings.TrimSpace(q.Get("program"))
	status := strings.TrimSpace(q.Get("status"))
	search := strings.TrimSpace(q.Get("search"))

	page, limit := parsePagination(q.Get("page"), q.Get("limit"))
	offset := (page - 1) * limit

	where := []string{"1=1"}
	args := []any{}
	idx := 1

	if program != "" {
		where = append(where, fmt.Sprintf("e.program::text = $%d", idx))
		args = append(args, program)
		idx++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("e.status::text = $%d", idx))
		args = append(args, status)
		idx++
	}
	if search != "" {
		where = append(where, fmt.Sprintf("(e.code ILIKE $%d OR e.title ILIKE $%d OR e.subject ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := h.pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM exams e WHERE "+whereSQL, args...).Scan(&total); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghitung daftar ujian")
		return
	}

	listArgs := append(args, limit, offset)
	rows, err := h.pool.Query(r.Context(), fmt.Sprintf(`
		SELECT e.id, e.code, e.title, e.program::text, e.subject, e.duration_minutes,
		       e.open_at, e.close_at, (e.token_hash IS NOT NULL) AS has_token,
		       e.shuffle_questions, e.shuffle_options, e.requires_exam_browser,
		       e.show_result_immediately, e.results_published_at, e.status::text,
		       (SELECT COUNT(*) FROM exam_questions eq WHERE eq.exam_id = e.id),
		       (SELECT COUNT(*) FROM exam_attempts ea WHERE ea.exam_id = e.id),
		       e.created_by, e.created_at
		FROM exams e
		WHERE %s
		ORDER BY e.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), listArgs...)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar ujian")
		return
	}
	defer rows.Close()

	items := make([]ExamItem, 0)
	for rows.Next() {
		var it ExamItem
		if err := rows.Scan(
			&it.ID, &it.Code, &it.Title, &it.Program, &it.Subject, &it.DurationMinutes,
			&it.OpenAt, &it.CloseAt, &it.HasToken, &it.ShuffleQuestions, &it.ShuffleOptions,
			&it.RequiresExamBrowser, &it.ShowResultImmediately, &it.ResultsPublishedAt, &it.Status,
			&it.QuestionCount, &it.AttemptCount, &it.CreatedBy, &it.CreatedAt,
		); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca data ujian")
			return
		}
		items = append(items, it)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"items": items,
		"meta": map[string]int{
			"page":  page,
			"limit": limit,
			"total": total,
		},
	})
}

type createExamRequest struct {
	Code                  string    `json:"code" validate:"omitempty,max=32"`
	Title                 string    `json:"title" validate:"required,min=2,max=160"`
	Program               string    `json:"program" validate:"required,oneof=A B C"`
	Subject               string    `json:"subject" validate:"required,min=1,max=80"`
	DurationMinutes       int       `json:"duration_minutes" validate:"required,gt=0,lte=600"`
	OpenAt                time.Time `json:"open_at" validate:"required"`
	CloseAt               time.Time `json:"close_at" validate:"required"`
	Token                 *string   `json:"token" validate:"omitempty,max=64"`
	ShuffleQuestions      *bool     `json:"shuffle_questions"`
	ShuffleOptions        *bool     `json:"shuffle_options"`
	RequiresExamBrowser   *bool     `json:"requires_exam_browser"`
	ShowResultImmediately *bool     `json:"show_result_immediately"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}

	var req createExamRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}
	if !req.CloseAt.After(req.OpenAt) {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "close_at harus lebih besar daripada open_at")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" {
		code = generateExamCode(req.Program)
	}

	var tokenHash *string
	if req.Token != nil && strings.TrimSpace(*req.Token) != "" {
		hStr, err := auth.HashPassword(strings.TrimSpace(*req.Token))
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengenkripsi token ujian")
			return
		}
		tokenHash = &hStr
	}

	shuffleQ := true
	if req.ShuffleQuestions != nil {
		shuffleQ = *req.ShuffleQuestions
	}
	shuffleO := true
	if req.ShuffleOptions != nil {
		shuffleO = *req.ShuffleOptions
	}
	reqBrowser := false
	if req.RequiresExamBrowser != nil {
		reqBrowser = *req.RequiresExamBrowser
	}
	showImm := false
	if req.ShowResultImmediately != nil {
		showImm = *req.ShowResultImmediately
	}

	var it ExamItem
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO exams (
			code, title, program, subject, duration_minutes, open_at, close_at,
			token_hash, shuffle_questions, shuffle_options, requires_exam_browser,
			show_result_immediately, created_by
		)
		VALUES ($1, $2, $3::program_type, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, code, title, program::text, subject, duration_minutes,
		          open_at, close_at, (token_hash IS NOT NULL), shuffle_questions, shuffle_options,
		          requires_exam_browser, show_result_immediately, results_published_at, status::text,
		          0, 0, created_by, created_at
	`, code, strings.TrimSpace(req.Title), req.Program, strings.TrimSpace(req.Subject),
		req.DurationMinutes, req.OpenAt.UTC(), req.CloseAt.UTC(), tokenHash,
		shuffleQ, shuffleO, reqBrowser, showImm, u.ID).Scan(
		&it.ID, &it.Code, &it.Title, &it.Program, &it.Subject, &it.DurationMinutes,
		&it.OpenAt, &it.CloseAt, &it.HasToken, &it.ShuffleQuestions, &it.ShuffleOptions,
		&it.RequiresExamBrowser, &it.ShowResultImmediately, &it.ResultsPublishedAt, &it.Status,
		&it.QuestionCount, &it.AttemptCount, &it.CreatedBy, &it.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			httpx.WriteError(w, http.StatusConflict, "DUPLICATE_CODE", "Kode ujian sudah digunakan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membuat paket ujian")
		return
	}

	httpx.JSON(w, http.StatusCreated, map[string]any{"exam": it})
}

type ExamQuestionItem struct {
	QuestionID     uuid.UUID          `json:"question_id"`
	OrderNo        int                `json:"order_no"`
	PointsOverride *float64           `json:"points_override"`
	Prompt         string             `json:"prompt"`
	MediaPath      *string            `json:"media_path"`
	MediaURL       *string            `json:"media_url"`
	Options        []questions.Option `json:"options"`
	CorrectOption  string             `json:"correct_option"`
	Points         float64            `json:"points"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var it ExamItem
	err = h.pool.QueryRow(r.Context(), `
		SELECT e.id, e.code, e.title, e.program::text, e.subject, e.duration_minutes,
		       e.open_at, e.close_at, (e.token_hash IS NOT NULL), e.shuffle_questions, e.shuffle_options,
		       e.requires_exam_browser, e.show_result_immediately, e.results_published_at, e.status::text,
		       (SELECT COUNT(*) FROM exam_questions eq WHERE eq.exam_id = e.id),
		       (SELECT COUNT(*) FROM exam_attempts ea WHERE ea.exam_id = e.id),
		       e.created_by, e.created_at
		FROM exams e
		WHERE e.id = $1
	`, examID).Scan(
		&it.ID, &it.Code, &it.Title, &it.Program, &it.Subject, &it.DurationMinutes,
		&it.OpenAt, &it.CloseAt, &it.HasToken, &it.ShuffleQuestions, &it.ShuffleOptions,
		&it.RequiresExamBrowser, &it.ShowResultImmediately, &it.ResultsPublishedAt, &it.Status,
		&it.QuestionCount, &it.AttemptCount, &it.CreatedBy, &it.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat detail ujian")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT question_id, order_no, points_override::float8, prompt_snapshot, media_path_snapshot, options_snapshot_json, correct_option_snapshot, points_snapshot::float8
		FROM exam_questions
		WHERE exam_id = $1
		ORDER BY order_no ASC
	`, examID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat soal ujian")
		return
	}
	defer rows.Close()

	attached := make([]ExamQuestionItem, 0)
	for rows.Next() {
		var eq ExamQuestionItem
		var optsRaw []byte
		if err := rows.Scan(&eq.QuestionID, &eq.OrderNo, &eq.PointsOverride, &eq.Prompt, &eq.MediaPath, &optsRaw, &eq.CorrectOption, &eq.Points); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca snapshot soal")
			return
		}
		_ = json.Unmarshal(optsRaw, &eq.Options)
		if eq.MediaPath != nil && *eq.MediaPath != "" {
			u := "/api/v1/media/" + strings.TrimPrefix(*eq.MediaPath, "/")
			eq.MediaURL = &u
		}
		attached = append(attached, eq)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"exam":      it,
		"questions": attached,
	})
}

type updateExamRequest struct {
	Code                  *string    `json:"code" validate:"omitempty,min=2,max=32"`
	Title                 *string    `json:"title" validate:"omitempty,min=2,max=160"`
	Subject               *string    `json:"subject" validate:"omitempty,min=1,max=80"`
	DurationMinutes       *int       `json:"duration_minutes" validate:"omitempty,gt=0,lte=600"`
	OpenAt                *time.Time `json:"open_at"`
	CloseAt               *time.Time `json:"close_at"`
	Token                 *string    `json:"token" validate:"omitempty,max=64"`
	ClearToken            *bool      `json:"clear_token"`
	ShuffleQuestions      *bool      `json:"shuffle_questions"`
	ShuffleOptions        *bool      `json:"shuffle_options"`
	RequiresExamBrowser   *bool      `json:"requires_exam_browser"`
	ShowResultImmediately *bool      `json:"show_result_immediately"`
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var req updateExamRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	var currentOpen, currentClose time.Time
	var existingTokenHash *string
	err = h.pool.QueryRow(r.Context(), `SELECT open_at, close_at, token_hash FROM exams WHERE id = $1`, examID).Scan(&currentOpen, &currentClose, &existingTokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memeriksa ujian")
		return
	}

	nextOpen := currentOpen
	if req.OpenAt != nil {
		nextOpen = req.OpenAt.UTC()
	}
	nextClose := currentClose
	if req.CloseAt != nil {
		nextClose = req.CloseAt.UTC()
	}
	if !nextClose.After(nextOpen) {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "close_at harus lebih besar daripada open_at")
		return
	}

	nextTokenHash := existingTokenHash
	if req.ClearToken != nil && *req.ClearToken {
		nextTokenHash = nil
	} else if req.Token != nil && strings.TrimSpace(*req.Token) != "" {
		hStr, err := auth.HashPassword(strings.TrimSpace(*req.Token))
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengenkripsi token")
			return
		}
		nextTokenHash = &hStr
	}

	var codePtr *string
	if req.Code != nil {
		c := strings.ToUpper(strings.TrimSpace(*req.Code))
		codePtr = &c
	}

	var it ExamItem
	err = h.pool.QueryRow(r.Context(), `
		UPDATE exams
		SET code = COALESCE($2, code),
		    title = COALESCE($3, title),
		    subject = COALESCE($4, subject),
		    duration_minutes = COALESCE($5, duration_minutes),
		    open_at = $6,
		    close_at = $7,
		    token_hash = $8,
		    shuffle_questions = COALESCE($9, shuffle_questions),
		    shuffle_options = COALESCE($10, shuffle_options),
		    requires_exam_browser = COALESCE($11, requires_exam_browser),
		    show_result_immediately = COALESCE($12, show_result_immediately),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, code, title, program::text, subject, duration_minutes,
		          open_at, close_at, (token_hash IS NOT NULL), shuffle_questions, shuffle_options,
		          requires_exam_browser, show_result_immediately, results_published_at, status::text,
		          (SELECT COUNT(*) FROM exam_questions eq WHERE eq.exam_id = id),
		          (SELECT COUNT(*) FROM exam_attempts ea WHERE ea.exam_id = id),
		          created_by, created_at
	`, examID, codePtr, req.Title, req.Subject, req.DurationMinutes, nextOpen, nextClose, nextTokenHash,
		req.ShuffleQuestions, req.ShuffleOptions, req.RequiresExamBrowser, req.ShowResultImmediately).Scan(
		&it.ID, &it.Code, &it.Title, &it.Program, &it.Subject, &it.DurationMinutes,
		&it.OpenAt, &it.CloseAt, &it.HasToken, &it.ShuffleQuestions, &it.ShuffleOptions,
		&it.RequiresExamBrowser, &it.ShowResultImmediately, &it.ResultsPublishedAt, &it.Status,
		&it.QuestionCount, &it.AttemptCount, &it.CreatedBy, &it.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			httpx.WriteError(w, http.StatusConflict, "DUPLICATE_CODE", "Kode ujian sudah digunakan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui ujian")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"exam": it})
}

type setExamQuestionsRequest struct {
	Items []struct {
		QuestionID     uuid.UUID `json:"question_id" validate:"required"`
		OrderNo        int       `json:"order_no" validate:"required,gt=0"`
		PointsOverride *float64  `json:"points_override" validate:"omitempty,gt=0"`
	} `json:"items" validate:"required,min=1,dive"`
}

func (h *Handler) SetQuestions(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var req setExamQuestionsRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	seenQ := make(map[uuid.UUID]struct{}, len(req.Items))
	for _, it := range req.Items {
		if _, dup := seenQ[it.QuestionID]; dup {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "question_id tidak boleh duplikat dalam satu paket ujian")
			return
		}
		seenQ[it.QuestionID] = struct{}{}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback(r.Context())

	var status string
	err = tx.QueryRow(r.Context(), `SELECT status::text FROM exams WHERE id = $1 FOR UPDATE`, examID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memeriksa status ujian")
		return
	}
	if status != "draft" {
		httpx.WriteError(w, http.StatusConflict, "EXAM_LOCKED", "Soal hanya dapat diubah saat ujian berstatus draft")
		return
	}

	if _, err := tx.Exec(r.Context(), `DELETE FROM exam_questions WHERE exam_id = $1`, examID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mereset daftar soal ujian")
		return
	}

	var maxScore float64
	for _, item := range req.Items {
		var prompt, correctOpt string
		var mediaPath *string
		var optsRaw []byte
		var basePoints float64
		err := tx.QueryRow(r.Context(), `
			SELECT prompt, media_path, options_json, correct_option, points::float8
			FROM questions
			WHERE id = $1 AND is_archived = FALSE
		`, item.QuestionID).Scan(&prompt, &mediaPath, &optsRaw, &correctOpt, &basePoints)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpx.WriteError(w, http.StatusUnprocessableEntity, "QUESTION_NOT_FOUND", "Salah satu soal tidak ditemukan atau sudah diarsipkan")
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengambil data bank soal")
			return
		}

		pts := basePoints
		if item.PointsOverride != nil {
			pts = *item.PointsOverride
		}
		maxScore += pts

		_, err = tx.Exec(r.Context(), `
			INSERT INTO exam_questions (
				exam_id, question_id, order_no, points_override,
				prompt_snapshot, media_path_snapshot, options_snapshot_json,
				correct_option_snapshot, points_snapshot
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)
		`, examID, item.QuestionID, item.OrderNo, item.PointsOverride, prompt, mediaPath, optsRaw, correctOpt, pts)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan snapshot soal ujian")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan daftar soal ujian")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"exam_id":        examID,
		"question_count": len(req.Items),
		"max_score":      maxScore,
	})
}

func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback(r.Context())

	var status string
	err = tx.QueryRow(r.Context(), `SELECT status::text FROM exams WHERE id = $1 FOR UPDATE`, examID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat status ujian")
		return
	}

	var qCount int
	if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM exam_questions WHERE exam_id = $1`, examID).Scan(&qCount); err != nil || qCount == 0 {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "NO_QUESTIONS", "Tambahkan minimal 1 soal sebelum mempublikasikan ujian")
		return
	}

	if status == "draft" {
		// Refresh snapshots from questions table one final time before locking exam as published.
		_, err = tx.Exec(r.Context(), `
			UPDATE exam_questions eq
			SET prompt_snapshot = q.prompt,
			    media_path_snapshot = q.media_path,
			    options_snapshot_json = q.options_json,
			    correct_option_snapshot = q.correct_option,
			    points_snapshot = COALESCE(eq.points_override, q.points)
			FROM questions q
			WHERE eq.exam_id = $1 AND q.id = eq.question_id
		`, examID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyegarkan snapshot soal")
			return
		}
	}

	var it ExamItem
	err = tx.QueryRow(r.Context(), `
		UPDATE exams
		SET status = 'published', updated_at = NOW()
		WHERE id = $1
		RETURNING id, code, title, program::text, subject, duration_minutes,
		          open_at, close_at, (token_hash IS NOT NULL), shuffle_questions, shuffle_options,
		          requires_exam_browser, show_result_immediately, results_published_at, status::text,
		          (SELECT COUNT(*) FROM exam_questions eq WHERE eq.exam_id = id),
		          (SELECT COUNT(*) FROM exam_attempts ea WHERE ea.exam_id = id),
		          created_by, created_at
	`, examID).Scan(
		&it.ID, &it.Code, &it.Title, &it.Program, &it.Subject, &it.DurationMinutes,
		&it.OpenAt, &it.CloseAt, &it.HasToken, &it.ShuffleQuestions, &it.ShuffleOptions,
		&it.RequiresExamBrowser, &it.ShowResultImmediately, &it.ResultsPublishedAt, &it.Status,
		&it.QuestionCount, &it.AttemptCount, &it.CreatedBy, &it.CreatedAt,
	)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mempublikasikan ujian")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan publikasi ujian")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"exam": it})
}

func (h *Handler) Close(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}

	var it ExamItem
	err = h.pool.QueryRow(r.Context(), `
		UPDATE exams
		SET status = 'closed', updated_at = NOW()
		WHERE id = $1
		RETURNING id, code, title, program::text, subject, duration_minutes,
		          open_at, close_at, (token_hash IS NOT NULL), shuffle_questions, shuffle_options,
		          requires_exam_browser, show_result_immediately, results_published_at, status::text,
		          (SELECT COUNT(*) FROM exam_questions eq WHERE eq.exam_id = id),
		          (SELECT COUNT(*) FROM exam_attempts ea WHERE ea.exam_id = id),
		          created_by, created_at
	`, examID).Scan(
		&it.ID, &it.Code, &it.Title, &it.Program, &it.Subject, &it.DurationMinutes,
		&it.OpenAt, &it.CloseAt, &it.HasToken, &it.ShuffleQuestions, &it.ShuffleOptions,
		&it.RequiresExamBrowser, &it.ShowResultImmediately, &it.ResultsPublishedAt, &it.Status,
		&it.QuestionCount, &it.AttemptCount, &it.CreatedBy, &it.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Ujian tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menutup ujian")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"exam": it})
}

type AttemptMonitoringItem struct {
	AttemptID      uuid.UUID  `json:"attempt_id"`
	StudentID      uuid.UUID  `json:"student_id"`
	Identifier     string     `json:"identifier"`
	StudentName    string     `json:"student_name"`
	Rombel         *string    `json:"rombel"`
	Status         string     `json:"status"`
	StartedAt      time.Time  `json:"started_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	SubmittedAt    *time.Time `json:"submitted_at"`
	ViolationCount int        `json:"violation_count"`
	ScoreTotal     *float64   `json:"score_total"`
	MaxScore       float64    `json:"max_score"`
}

func (h *Handler) ListAttempts(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}
	page, limit := parsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("limit"))
	offset := (page - 1) * limit

	var total int
	if err := h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM exam_attempts WHERE exam_id = $1`, examID).Scan(&total); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghitung attempt ujian")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT ea.id, ea.student_id, u.identifier, u.full_name, u.rombel,
		       ea.status::text, ea.started_at, ea.expires_at, ea.submitted_at,
		       ea.violation_count, ea.score_total::float8, ea.max_score::float8
		FROM exam_attempts ea
		JOIN users u ON u.id = ea.student_id
		WHERE ea.exam_id = $1
		ORDER BY ea.started_at DESC
		LIMIT $2 OFFSET $3
	`, examID, limit, offset)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar attempt")
		return
	}
	defer rows.Close()

	items := make([]AttemptMonitoringItem, 0)
	for rows.Next() {
		var it AttemptMonitoringItem
		if err := rows.Scan(
			&it.AttemptID, &it.StudentID, &it.Identifier, &it.StudentName, &it.Rombel,
			&it.Status, &it.StartedAt, &it.ExpiresAt, &it.SubmittedAt,
			&it.ViolationCount, &it.ScoreTotal, &it.MaxScore,
		); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca data attempt")
			return
		}
		items = append(items, it)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"items": items,
		"meta":  map[string]int{"page": page, "limit": limit, "total": total},
	})
}

func (h *Handler) ListAttemptEvents(w http.ResponseWriter, r *http.Request) {
	examID, err := uuid.Parse(chi.URLParam(r, "examId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID ujian tidak valid")
		return
	}
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID attempt tidak valid")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT ev.id, ev.event_type, ev.metadata_json, ev.created_at
		FROM exam_events ev
		JOIN exam_attempts ea ON ea.id = ev.attempt_id
		WHERE ev.attempt_id = $1 AND ea.exam_id = $2
		ORDER BY ev.created_at DESC
		LIMIT 200
	`, attemptID, examID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat log event")
		return
	}
	defer rows.Close()

	type eventItem struct {
		ID        int64           `json:"id"`
		EventType string          `json:"event_type"`
		Metadata  json.RawMessage `json:"metadata"`
		CreatedAt time.Time       `json:"created_at"`
	}
	items := make([]eventItem, 0)
	for rows.Next() {
		var ev eventItem
		if err := rows.Scan(&ev.ID, &ev.EventType, &ev.Metadata, &ev.CreatedAt); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca log event")
			return
		}
		items = append(items, ev)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) StudentList(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok || u.Program == nil {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Akun peserta tidak memiliki program kesetaraan")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT e.id, e.code, e.title, e.subject, e.duration_minutes, e.open_at, e.close_at,
		       (e.token_hash IS NOT NULL) AS requires_token,
		       e.requires_exam_browser, e.status::text,
		       e.show_result_immediately, e.results_published_at,
		       ea.id, ea.status::text, ea.score_total::float8,
		       COALESCE(NULLIF(ea.max_score, 0), (SELECT COALESCE(SUM(eq.points_snapshot), 0) FROM exam_questions eq WHERE eq.exam_id = e.id))::float8
		FROM exams e
		LEFT JOIN exam_attempts ea ON ea.exam_id = e.id AND ea.student_id = $1
		WHERE e.program = $2::program_type
		  AND e.status IN ('published', 'closed')
		ORDER BY e.open_at DESC
	`, u.ID, *u.Program)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar ujian peserta")
		return
	}
	defer rows.Close()

	type studentExamItem struct {
		ExamID              uuid.UUID  `json:"exam_id"`
		Code                string     `json:"code"`
		Title               string     `json:"title"`
		Subject             string     `json:"subject"`
		DurationMinutes     int        `json:"duration_minutes"`
		OpenAt              time.Time  `json:"open_at"`
		CloseAt             time.Time  `json:"close_at"`
		RequiresToken       bool       `json:"requires_token"`
		RequiresExamBrowser bool       `json:"requires_exam_browser"`
		ExamStatus          string     `json:"exam_status"`
		AttemptID           *uuid.UUID `json:"attempt_id"`
		AttemptStatus       *string    `json:"attempt_status"`
		ResultsPublished    bool       `json:"results_published"`
		ScoreTotal          *float64   `json:"score_total"`
		MaxScore            float64    `json:"max_score"`
	}

	items := make([]studentExamItem, 0)
	for rows.Next() {
		var it studentExamItem
		var showImm bool
		var pubAt *time.Time
		var rawScore *float64
		if err := rows.Scan(
			&it.ExamID, &it.Code, &it.Title, &it.Subject, &it.DurationMinutes, &it.OpenAt, &it.CloseAt,
			&it.RequiresToken, &it.RequiresExamBrowser, &it.ExamStatus,
			&showImm, &pubAt, &it.AttemptID, &it.AttemptStatus, &rawScore, &it.MaxScore,
		); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca daftar ujian peserta")
			return
		}
		it.ResultsPublished = showImm || pubAt != nil
		if it.ResultsPublished && it.AttemptStatus != nil && (*it.AttemptStatus == "graded" || *it.AttemptStatus == "submitted" || *it.AttemptStatus == "expired") {
			it.ScoreTotal = rawScore
		}
		items = append(items, it)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func generateExamCode(program string) string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return fmt.Sprintf("CBT-%s-%s", program, strings.ToUpper(hex.EncodeToString(b)))
}

func parsePagination(pageStr, limitStr string) (int, int) {
	page, err := strconv.Atoi(strings.TrimSpace(pageStr))
	if err != nil || page < 1 {
		page = 1
	}
	limit, err := strconv.Atoi(strings.TrimSpace(limitStr))
	if err != nil || limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}
