package questions

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/auth"
	"pkbm-cbt/backend/internal/httpx"
)

type Handler struct {
	pool *pgxpool.Pool
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

type Option struct {
	Key  string `json:"key" validate:"required,min=1,max=8"`
	Text string `json:"text" validate:"required,min=1"`
}

type QuestionItem struct {
	ID            uuid.UUID `json:"id"`
	AuthorID      uuid.UUID `json:"author_id"`
	Program       string    `json:"program"`
	Subject       string    `json:"subject"`
	Prompt        string    `json:"prompt"`
	MediaPath     *string   `json:"media_path"`
	MediaURL      *string   `json:"media_url"`
	Options       []Option  `json:"options"`
	CorrectOption string    `json:"correct_option"`
	Points        float64   `json:"points"`
	IsArchived    bool      `json:"is_archived"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	program := strings.TrimSpace(q.Get("program"))
	subject := strings.TrimSpace(q.Get("subject"))
	search := strings.TrimSpace(q.Get("search"))
	isArchived := false
	if v := strings.TrimSpace(q.Get("is_archived")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			isArchived = b
		}
	}

	page, limit := parsePagination(q.Get("page"), q.Get("limit"))
	offset := (page - 1) * limit

	where := []string{"is_archived = $1"}
	args := []any{isArchived}
	idx := 2

	if program != "" {
		where = append(where, fmt.Sprintf("program::text = $%d", idx))
		args = append(args, program)
		idx++
	}
	if subject != "" {
		where = append(where, fmt.Sprintf("subject ILIKE $%d", idx))
		args = append(args, "%"+subject+"%")
		idx++
	}
	if search != "" {
		where = append(where, fmt.Sprintf("(prompt ILIKE $%d OR subject ILIKE $%d)", idx, idx))
		args = append(args, "%"+search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := h.pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM questions WHERE "+whereSQL, args...).Scan(&total); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghitung bank soal")
		return
	}

	listArgs := append(args, limit, offset)
	rows, err := h.pool.Query(r.Context(), fmt.Sprintf(`
		SELECT id, author_id, program::text, subject, prompt, media_path, options_json, correct_option, points::float8, is_archived, created_at::text, updated_at::text
		FROM questions
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), listArgs...)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat bank soal")
		return
	}
	defer rows.Close()

	items := make([]QuestionItem, 0)
	for rows.Next() {
		item, err := scanQuestionRow(rows)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca data soal")
			return
		}
		items = append(items, item)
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

type upsertQuestionRequest struct {
	Program       string   `json:"program" validate:"required,oneof=A B C"`
	Subject       string   `json:"subject" validate:"required,min=1,max=80"`
	Prompt        string   `json:"prompt" validate:"required,min=1"`
	MediaPath     *string  `json:"media_path" validate:"omitempty,max=500"`
	Options       []Option `json:"options" validate:"required,min=4,max=5,dive"`
	CorrectOption string   `json:"correct_option" validate:"required,min=1,max=8"`
	Points        float64  `json:"points" validate:"required,gt=0"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}

	var req upsertQuestionRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}
	if errMsg := validateOptions(req.Options, req.CorrectOption); errMsg != "" {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", errMsg)
		return
	}

	optsJSON, err := json.Marshal(req.Options)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyerialisasi opsi soal")
		return
	}

	row := h.pool.QueryRow(r.Context(), `
		INSERT INTO questions (author_id, program, subject, prompt, media_path, options_json, correct_option, points)
		VALUES ($1, $2::program_type, $3, $4, $5, $6::jsonb, $7, $8)
		RETURNING id, author_id, program::text, subject, prompt, media_path, options_json, correct_option, points::float8, is_archived, created_at::text, updated_at::text
	`, u.ID, req.Program, strings.TrimSpace(req.Subject), strings.TrimSpace(req.Prompt), normalizeMediaPath(req.MediaPath), optsJSON, strings.TrimSpace(req.CorrectOption), req.Points)

	item, err := scanQuestionRow(row)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan soal")
		return
	}

	httpx.JSON(w, http.StatusCreated, map[string]any{"question": item})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "questionId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID soal tidak valid")
		return
	}

	row := h.pool.QueryRow(r.Context(), `
		SELECT id, author_id, program::text, subject, prompt, media_path, options_json, correct_option, points::float8, is_archived, created_at::text, updated_at::text
		FROM questions
		WHERE id = $1
	`, id)
	item, err := scanQuestionRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Soal tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat soal")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"question": item})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "questionId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID soal tidak valid")
		return
	}

	var req upsertQuestionRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}
	if errMsg := validateOptions(req.Options, req.CorrectOption); errMsg != "" {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", errMsg)
		return
	}

	optsJSON, err := json.Marshal(req.Options)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyerialisasi opsi soal")
		return
	}

	row := h.pool.QueryRow(r.Context(), `
		UPDATE questions
		SET program = $2::program_type,
		    subject = $3,
		    prompt = $4,
		    media_path = $5,
		    options_json = $6::jsonb,
		    correct_option = $7,
		    points = $8,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, author_id, program::text, subject, prompt, media_path, options_json, correct_option, points::float8, is_archived, created_at::text, updated_at::text
	`, id, req.Program, strings.TrimSpace(req.Subject), strings.TrimSpace(req.Prompt), normalizeMediaPath(req.MediaPath), optsJSON, strings.TrimSpace(req.CorrectOption), req.Points)

	item, err := scanQuestionRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Soal tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui soal")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"question": item})
}

func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "questionId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID soal tidak valid")
		return
	}

	tag, err := h.pool.Exec(r.Context(), `UPDATE questions SET is_archived = TRUE, updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengarsipkan soal")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Soal tidak ditemukan")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"archived": true})
}

func validateOptions(opts []Option, correctKey string) string {
	keys := make(map[string]struct{}, len(opts))
	for _, o := range opts {
		k := strings.TrimSpace(o.Key)
		if _, dup := keys[k]; dup {
			return "Key opsi pilihan ganda tidak boleh duplikat"
		}
		keys[k] = struct{}{}
	}
	if _, ok := keys[strings.TrimSpace(correctKey)]; !ok {
		return "correct_option harus cocok dengan salah satu key opsi"
	}
	return ""
}

func normalizeMediaPath(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil
	}
	return &t
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanQuestionRow(r rowScanner) (QuestionItem, error) {
	var item QuestionItem
	var optsBytes []byte
	err := r.Scan(
		&item.ID,
		&item.AuthorID,
		&item.Program,
		&item.Subject,
		&item.Prompt,
		&item.MediaPath,
		&optsBytes,
		&item.CorrectOption,
		&item.Points,
		&item.IsArchived,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return item, err
	}
	if err := json.Unmarshal(optsBytes, &item.Options); err != nil {
		return item, err
	}
	if item.MediaPath != nil && *item.MediaPath != "" {
		u := "/api/v1/media/" + strings.TrimPrefix(*item.MediaPath, "/")
		item.MediaURL = &u
	}
	return item, nil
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
