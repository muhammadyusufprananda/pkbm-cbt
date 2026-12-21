package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/config"
	"pkbm-cbt/backend/internal/httpx"
)

type Handler struct {
	pool    *pgxpool.Pool
	cfg     config.Config
	limiter *LoginRateLimiter
}

func NewHandler(pool *pgxpool.Pool, cfg config.Config) *Handler {
	return &Handler{
		pool:    pool,
		cfg:     cfg,
		limiter: NewLoginRateLimiter(5, 5*time.Minute),
	}
}

type loginRequest struct {
	Identifier string `json:"identifier" validate:"required,min=1,max=64"`
	PIN        string `json:"pin" validate:"required,min=1,max=128"`
	ClientMode string `json:"client_mode" validate:"omitempty,oneof=web exam_browser"`
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if fields, err := httpx.DecodeAndValidate(r, &req); err != nil {
		httpx.WriteValidationError(w, fields, err)
		return
	}

	identifier := strings.TrimSpace(req.Identifier)
	clientMode := req.ClientMode
	if clientMode == "" {
		clientMode = "web"
	}

	rateKey := r.RemoteAddr + "|" + strings.ToLower(identifier)
	if h.limiter.IsLimited(rateKey) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak percobaan login gagal. Coba lagi dalam beberapa menit.")
		return
	}

	var u User
	var passwordHash string
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, identifier, password_hash, full_name, role::text, program::text, rombel, is_active
		FROM users
		WHERE identifier = $1
	`, identifier).Scan(
		&u.ID, &u.Identifier, &passwordHash, &u.FullName, &u.Role, &u.Program, &u.Rombel, &u.IsActive,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			h.limiter.RecordFailure(rateKey)
			httpx.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Nomor peserta/NISN atau PIN salah")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memproses login")
		return
	}

	if !u.IsActive {
		httpx.WriteError(w, http.StatusForbidden, "ACCOUNT_INACTIVE", "Akun Anda sedang dinonaktifkan. Hubungi admin.")
		return
	}

	if !VerifyPassword(passwordHash, req.PIN) {
		h.limiter.RecordFailure(rateKey)
		httpx.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Nomor peserta/NISN atau PIN salah")
		return
	}

	h.limiter.Reset(rateKey)

	rawToken, tokenHash, err := GenerateRandomToken(32)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membuat sesi login")
		return
	}

	expiresAt := time.Now().UTC().Add(time.Duration(h.cfg.SessionTTLHours) * time.Hour)
	_, err = h.pool.Exec(r.Context(), `
		INSERT INTO sessions (token_hash, user_id, client_mode, expires_at)
		VALUES ($1, $2, $3, $4)
	`, tokenHash, u.ID, clientMode, expiresAt)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan sesi login")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.CookieSecure,
	})

	httpx.JSON(w, http.StatusOK, map[string]any{
		"user": u,
	})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
		tokenHash := HashToken(cookie.Value)
		_, _ = h.pool.Exec(r.Context(), `UPDATE sessions SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.CookieSecure,
	})

	httpx.JSON(w, http.StatusOK, map[string]bool{"logged_out": true})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": u})
}
