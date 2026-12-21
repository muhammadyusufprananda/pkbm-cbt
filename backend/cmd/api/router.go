package main

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/attempts"
	"pkbm-cbt/backend/internal/auth"
	"pkbm-cbt/backend/internal/config"
	"pkbm-cbt/backend/internal/exams"
	"pkbm-cbt/backend/internal/httpx"
	"pkbm-cbt/backend/internal/questions"
	"pkbm-cbt/backend/internal/results"
	"pkbm-cbt/backend/internal/users"
)

func NewRouter(pool *pgxpool.Pool, cfg config.Config) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Exam-Client", "X-Exam-Client-Timestamp", "X-Exam-Client-Signature"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Database connection unavailable")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{
			"status": "ok",
			"db":     "ok",
		})
	})

	authH := auth.NewHandler(pool, cfg)
	usersH := users.NewHandler(pool)
	questionsH := questions.NewHandler(pool)
	mediaH := questions.NewMediaHandler(cfg)
	examsH := exams.NewHandler(pool)
	attemptsH := attempts.NewHandler(pool, cfg)
	resultsH := results.NewHandler(pool)

	r.Route("/api/v1", func(api chi.Router) {
		api.Post("/auth/login", authH.Login)
		api.Post("/auth/logout", authH.Logout)

		api.Group(func(authed chi.Router) {
			authed.Use(auth.RequireAuth(pool))

			authed.Get("/auth/me", authH.Me)
			authed.Get("/media/*", mediaH.Serve)

			// Admin only
			authed.Group(func(admin chi.Router) {
				admin.Use(auth.RequireRole("admin"))
				admin.Get("/admin/users", usersH.ListUsers)
				admin.Post("/admin/users", usersH.CreateUser)
				admin.Patch("/admin/users/{userId}", usersH.UpdateUser)
				admin.Post("/admin/users/{userId}/reset-pin", usersH.ResetPIN)
				admin.Post("/admin/users/import-csv", usersH.ImportCSV)

				admin.Post("/exams/{examId}/publish-results", resultsH.PublishResults)
				admin.Get("/exams/{examId}/results/export.csv", resultsH.ExportCSV)
			})

			// Admin & Tutor
			authed.Group(func(staff chi.Router) {
				staff.Use(auth.RequireRole("admin", "tutor"))
				staff.Get("/dashboard/summary", examsH.DashboardSummary)

				staff.Post("/media/upload", mediaH.Upload)
				staff.Get("/questions", questionsH.List)
				staff.Post("/questions", questionsH.Create)
				staff.Get("/questions/{questionId}", questionsH.Get)
				staff.Patch("/questions/{questionId}", questionsH.Update)
				staff.Delete("/questions/{questionId}", questionsH.Archive)

				staff.Get("/exams", examsH.List)
				staff.Post("/exams", examsH.Create)
				staff.Get("/exams/{examId}", examsH.Get)
				staff.Patch("/exams/{examId}", examsH.Update)
				staff.Put("/exams/{examId}/questions", examsH.SetQuestions)
				staff.Post("/exams/{examId}/publish", examsH.Publish)
				staff.Post("/exams/{examId}/close", examsH.Close)
				staff.Get("/exams/{examId}/attempts", examsH.ListAttempts)
				staff.Get("/exams/{examId}/attempts/{attemptId}/events", examsH.ListAttemptEvents)
			})

			// Student
			authed.Group(func(student chi.Router) {
				student.Use(auth.RequireRole("student"))
				student.Get("/student/exams", examsH.StudentList)
				student.Get("/student/attempts/{attemptId}/result", attemptsH.StudentResult)

				student.Post("/exams/{examId}/start", attemptsH.StartAttempt)
				student.Get("/attempts/{attemptId}", attemptsH.GetAttempt)
				student.Patch("/attempts/{attemptId}/answers", attemptsH.UpsertAnswer)
				student.Post("/attempts/{attemptId}/events", attemptsH.RecordEvent)
				student.Post("/attempts/{attemptId}/submit", attemptsH.SubmitAttempt)
			})
		})
	})

	return r
}
