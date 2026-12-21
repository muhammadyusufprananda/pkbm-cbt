package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/httpx"
)

const SessionCookieName = "pkbm_session"

type contextKey string

const userContextKey contextKey = "auth_user"

type User struct {
	ID         uuid.UUID `json:"id"`
	Identifier string    `json:"identifier"`
	FullName   string    `json:"full_name"`
	Role       string    `json:"role"`
	Program    *string   `json:"program"`
	Rombel     *string   `json:"rombel"`
	IsActive   bool      `json:"is_active"`
	ClientMode string    `json:"-"`
}

func UserFromContext(ctx context.Context) (*User, bool) {
	u, ok := ctx.Value(userContextKey).(*User)
	return u, ok
}

func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, userContextKey, u)
}

func RequireAuth(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || strings.TrimSpace(cookie.Value) == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak ditemukan, silakan login kembali")
				return
			}

			tokenHash := HashToken(cookie.Value)
			var u User
			var sessionID uuid.UUID

			err = pool.QueryRow(r.Context(), `
				SELECT s.id, s.client_mode, u.id, u.identifier, u.full_name, u.role::text, u.program::text, u.rombel, u.is_active
				FROM sessions s
				JOIN users u ON u.id = s.user_id
				WHERE s.token_hash = $1
				  AND s.revoked_at IS NULL
				  AND s.expires_at > NOW()
				  AND u.is_active = TRUE
			`, tokenHash).Scan(
				&sessionID, &u.ClientMode, &u.ID, &u.Identifier, &u.FullName, &u.Role, &u.Program, &u.Rombel, &u.IsActive,
			)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid atau sudah berakhir")
					return
				}
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memverifikasi sesi")
				return
			}

			_, _ = pool.Exec(r.Context(), `UPDATE sessions SET last_seen_at = NOW() WHERE id = $1`, sessionID)

			ctx := WithUser(r.Context(), &u)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := UserFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
				return
			}
			if _, ok := allowed[u.Role]; !ok {
				httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki izin untuk mengakses fitur ini")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func VerifyExamBrowserHeaders(r *http.Request, secret string) bool {
	client := strings.TrimSpace(r.Header.Get("X-Exam-Client"))
	tsStr := strings.TrimSpace(r.Header.Get("X-Exam-Client-Timestamp"))
	sigHex := strings.TrimSpace(r.Header.Get("X-Exam-Client-Signature"))
	if client == "" || tsStr == "" || sigHex == "" || secret == "" {
		return false
	}

	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return false
	}
	if math.Abs(float64(time.Now().Unix()-ts)) > 300 {
		return false
	}

	providedSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(client + ":" + tsStr))
	expectedSig := mac.Sum(nil)

	return hmac.Equal(providedSig, expectedSig)
}
