package users

import (
	"crypto/rand"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

type UserItem struct {
	ID         uuid.UUID `json:"id"`
	Identifier string    `json:"identifier"`
	FullName   string    `json:"full_name"`
	Role       string    `json:"role"`
	Program    *string   `json:"program"`
	Rombel     *string   `json:"rombel"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  string    `json:"created_at"`
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	role := strings.TrimSpace(q.Get("role"))
	program := strings.TrimSpace(q.Get("program"))
	isActiveStr := strings.TrimSpace(q.Get("is_active"))
	search := strings.TrimSpace(q.Get("search"))

	page, limit := parsePagination(q.Get("page"), q.Get("limit"))
	offset := (page - 1) * limit

	where := []string{"1=1"}
	args := []any{}
	idx := 1

	if role != "" {
		where = append(where, fmt.Sprintf("role::text = $%d", idx))
		args = append(args, role)
		idx++
	}
	if program != "" {
		where = append(where, fmt.Sprintf("program::text = $%d", idx))
		args = append(args, program)
		idx++
	}
	if isActiveStr != "" {
		if b, err := strconv.ParseBool(isActiveStr); err == nil {
			where = append(where, fmt.Sprintf("is_active = $%d", idx))
			args = append(args, b)
			idx++
		}
	}
	if search != "" {
		where = append(where, fmt.Sprintf("(identifier ILIKE $%d OR full_name ILIKE $%d OR COALESCE(rombel, '') ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	err := h.pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM users WHERE "+whereSQL, args...).Scan(&total)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghitung data pengguna")
		return
	}

	listArgs := append(args, limit, offset)
	rows, err := h.pool.Query(r.Context(), fmt.Sprintf(`
		SELECT id, identifier, full_name, role::text, program::text, rombel, is_active, created_at::text
		FROM users
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), listArgs...)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar pengguna")
		return
	}
	defer rows.Close()

	items := make([]UserItem, 0)
	for rows.Next() {
		var it UserItem
		if err := rows.Scan(&it.ID, &it.Identifier, &it.FullName, &it.Role, &it.Program, &it.Rombel, &it.IsActive, &it.CreatedAt); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca data pengguna")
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

type createUserRequest struct {
	Identifier string  `json:"identifier" validate:"required,min=2,max=64"`
	FullName   string  `json:"full_name" validate:"required,min=2,max=120"`
	PIN        string  `json:"pin" validate:"required,min=4,max=64"`
	Role       string  `json:"role" validate:"required,oneof=admin tutor student"`
	Program    *string `json:"program" validate:"omitempty,oneof=A B C"`
	Rombel     *string `json:"rombel" validate:"omitempty,max=64"`
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	req.Identifier = strings.TrimSpace(req.Identifier)
	req.FullName = strings.TrimSpace(req.FullName)
	if req.Role == "student" && (req.Program == nil || *req.Program == "") {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Program (A/B/C) wajib diisi untuk peserta")
		return
	}

	hash, err := auth.HashPassword(req.PIN)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengenkripsi PIN")
		return
	}

	var u UserItem
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO users (identifier, password_hash, full_name, role, program, rombel)
		VALUES ($1, $2, $3, $4::user_role, $5::program_type, $6)
		RETURNING id, identifier, full_name, role::text, program::text, rombel, is_active, created_at::text
	`, req.Identifier, hash, req.FullName, req.Role, req.Program, trimPtr(req.Rombel)).Scan(
		&u.ID, &u.Identifier, &u.FullName, &u.Role, &u.Program, &u.Rombel, &u.IsActive, &u.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			httpx.WriteError(w, http.StatusConflict, "DUPLICATE_IDENTIFIER", "Identifier / NISN sudah terdaftar")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membuat akun pengguna")
		return
	}

	httpx.JSON(w, http.StatusCreated, map[string]any{"user": u})
}

type updateUserRequest struct {
	FullName *string `json:"full_name" validate:"omitempty,min=2,max=120"`
	Program  *string `json:"program" validate:"omitempty,oneof=A B C"`
	Rombel   *string `json:"rombel" validate:"omitempty,max=64"`
	IsActive *bool   `json:"is_active"`
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	userID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID pengguna tidak valid")
		return
	}

	var req updateUserRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	var u UserItem
	err = h.pool.QueryRow(r.Context(), `
		UPDATE users
		SET full_name = COALESCE($2, full_name),
		    program = COALESCE($3::program_type, program),
		    rombel = COALESCE($4, rombel),
		    is_active = COALESCE($5, is_active),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, identifier, full_name, role::text, program::text, rombel, is_active, created_at::text
	`, userID, trimPtr(req.FullName), req.Program, trimPtr(req.Rombel), req.IsActive).Scan(
		&u.ID, &u.Identifier, &u.FullName, &u.Role, &u.Program, &u.Rombel, &u.IsActive, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Pengguna tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui pengguna")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"user": u})
}

type resetPINRequest struct {
	NewPIN string `json:"new_pin" validate:"omitempty,min=4,max=64"`
}

func (h *Handler) ResetPIN(w http.ResponseWriter, r *http.Request) {
	userID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "ID pengguna tidak valid")
		return
	}

	var req resetPINRequest
	if r.Body != nil && r.ContentLength != 0 {
		if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
			httpx.WriteValidationError(w, fields, err)
			return
		}
	}

	pin := strings.TrimSpace(req.NewPIN)
	if pin == "" {
		pin, err = generateNumericPIN(6)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membuat PIN acak")
			return
		}
	}

	hash, err := auth.HashPassword(pin)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengenkripsi PIN baru")
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1
	`, userID, hash)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mereset PIN")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Pengguna tidak ditemukan")
		return
	}

	_, _ = h.pool.Exec(r.Context(), `UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"user_id":       userID,
		"temporary_pin": pin,
	})
}

type csvRowError struct {
	Row        int    `json:"row"`
	Identifier string `json:"identifier"`
	Reason     string `json:"reason"`
}

func (h *Handler) ImportCSV(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "File multipart tidak valid")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "Field file CSV wajib disertakan")
		return
	}
	defer file.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(file, 10<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "Gagal membaca file CSV")
		return
	}
	content := strings.TrimPrefix(string(rawBytes), "\xef\xbb\xbf")
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	records, err := reader.ReadAll()
	if err != nil || len(records) < 2 {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "CSV harus memiliki header dan minimal 1 baris data")
		return
	}

	colIdx := map[string]int{}
	for i, hName := range records[0] {
		colIdx[strings.ToLower(strings.TrimSpace(hName))] = i
	}
	for _, requiredCol := range []string{"identifier", "full_name", "pin"} {
		if _, ok := colIdx[requiredCol]; !ok {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Header CSV wajib mengandung kolom: identifier, full_name, pin")
			return
		}
	}

	seenInFile := make(map[string]struct{})
	rowErrors := make([]csvRowError, 0)
	inserted := 0
	totalRows := len(records) - 1

	for i := 1; i < len(records); i++ {
		rec := records[i]
		rowNum := i + 1
		getCol := func(name string) string {
			idx, ok := colIdx[name]
			if !ok || idx >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[idx])
		}

		identifier := getCol("identifier")
		fullName := getCol("full_name")
		pin := getCol("pin")
		role := strings.ToLower(getCol("role"))
		if role == "" {
			role = "student"
		}
		program := strings.ToUpper(getCol("program"))
		rombel := getCol("rombel")

		if identifier == "" {
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "identifier wajib diisi"})
			continue
		}
		if _, dup := seenInFile[identifier]; dup {
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "duplikasi identifier di dalam CSV"})
			continue
		}
		seenInFile[identifier] = struct{}{}

		if fullName == "" {
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "full_name wajib diisi"})
			continue
		}
		if len(pin) < 4 {
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "pin minimal 4 karakter"})
			continue
		}
		if role != "admin" && role != "tutor" && role != "student" {
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "role harus admin, tutor, atau student"})
			continue
		}
		var progPtr *string
		if role == "student" {
			if program != "A" && program != "B" && program != "C" {
				rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "program harus A, B, atau C untuk peserta"})
				continue
			}
			progPtr = &program
		} else if program == "A" || program == "B" || program == "C" {
			progPtr = &program
		}

		var rombelPtr *string
		if rombel != "" {
			rombelPtr = &rombel
		}

		hash, err := auth.HashPassword(pin)
		if err != nil {
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "gagal hash PIN"})
			continue
		}

		_, err = h.pool.Exec(r.Context(), `
			INSERT INTO users (identifier, password_hash, full_name, role, program, rombel)
			VALUES ($1, $2, $3, $4::user_role, $5::program_type, $6)
		`, identifier, hash, fullName, role, progPtr, rombelPtr)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "identifier sudah terdaftar"})
				continue
			}
			rowErrors = append(rowErrors, csvRowError{Row: rowNum, Identifier: identifier, Reason: "gagal menyimpan ke database"})
			continue
		}
		inserted++
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"total_rows": totalRows,
		"inserted":   inserted,
		"skipped":    len(rowErrors),
		"errors":     rowErrors,
	})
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

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}

func generateNumericPIN(digits int) (string, error) {
	out := make([]byte, digits)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		out[i] = byte('0' + n.Int64())
	}
	return string(out), nil
}
