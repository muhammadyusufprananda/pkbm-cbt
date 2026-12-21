# AGENTS.md — PKBM CBT (Single-Tenant, Desktop-First)

## 1. Tujuan & Cakupan
Dokumen ini adalah panduan kerja untuk agen coding (t3code) pada proyek **PKBM CBT** (sistem ujian berbasis komputer *single-tenant* untuk Paket A, B, dan C).
Fase saat ini berfokus pada **Backend API (Go)** dan **Web Portal/Dashboard (React/Vite/TS + Tailwind + shadcn/ui)** yang berjalan di **1 VPS (Docker Compose)**, dengan **placeholder/gate** untuk **Browser Ujian Desktop** di fase berikutnya.

## 2. Tech Stack Terkunci
- **Repo:** Monorepo (`backend/`, `web/`, `docs/`, `deploy/`).
- **Backend:** Go (latest stable), router ringan (`chi` atau `net/http`), `pgx/v5`, migrasi SQL (`goose`), validasi `go-playground/validator/v10`.
- **Database:** PostgreSQL (single-tenant).
- **Frontend:** Vite + React + TypeScript + Tailwind CSS + shadcn/ui (monochrome minimalist).
- **Auth:** Session cookie `HttpOnly; SameSite=Lax; Secure` berbasis token acak yang di-hash dan disimpan di tabel `sessions` PostgreSQL.
- **Storage Media:** Direktori lokal VPS (di-mount via Docker volume), gambar dikompres saat upload.
- **Deployment:** Docker Compose (Go API + PostgreSQL + Caddy/Nginx).

## 3. Batasan MVP (Jangan Diperluas Tanpa Instruksi)
- Tipe soal MVP: **Pilihan Ganda (1 jawaban benar)** saja.
- Skoring MVP: akumulasi `points` per soal di server (tanpa minus/penalti).
- Attempt: **1 attempt per peserta per ujian** (`UNIQUE(exam_id, student_id)`).
- Hasil ujian: default ditahan (`show_result_immediately = false`) sampai dipublikasikan.
- Token ujian: opsional per paket (disimpan sebagai hash).
- Anti-curang MVP: catat event (`blur`, `minimize`, dll.) ke `exam_events` + peringatan; **jangan** aktifkan auto-submit otomatis karena pelanggaran di default MVP.
- Browser Ujian Desktop: **jangan** bangun aplikasi desktop-nya di fase ini; cukup siapkan flag `requires_exam_browser` dan middleware guard/placeholder di backend.

## 4. Aturan Keamanan & Integritas Data (Wajib)
1. **Never leak answer keys:** Endpoint soal untuk `student` tidak boleh menyertakan kunci jawaban atau metadata grading.
2. **Server-authoritative timer:** `expires_at` dan sisa waktu selalu dihitung di server dari `started_at + duration_minutes`.
3. **Transaksi & locking:** `StartAttempt`, `UpsertAnswer`, dan `SubmitAttempt` harus idempotent dan aman dari race condition (`FOR UPDATE` / `ON CONFLICT`).
4. **Error contract konsisten:** Selalu kembalikan JSON `{ "error": { "code": "...", "message": "..." } }` dengan HTTP status yang tepat.
5. **Validasi input:** Validasi semua payload di boundary handler (`validator/v10` di Go, `zod` di `web/`).

## 5. Konvensi Struktur Folder
- `backend/cmd/api/main.go` — entrypoint, wiring DB, middleware, routes.
- `backend/internal/auth/` — login NISN/PIN, session store, RBAC & browser-gate middleware.
- `backend/internal/users/` — CRUD user, import CSV.
- `backend/internal/questions/` — CRUD bank soal PG, upload media terkompres.
- `backend/internal/exams/` — paket ujian, token hash, start attempt, deterministic shuffle.
- `backend/internal/attempts/` — upsert jawaban, heartbeat/events, submit & auto-grade.
- `backend/internal/results/` — rekap nilai, publikasi hasil, export CSV.
- `backend/migrations/` — file SQL `goose`.
- `web/src/pages/` — Login, Admin/Tutor Dashboard, Exam Split-Screen.
- `web/src/components/ui/` — komponen shadcn/ui.

## 6. Workflow Eksekusi untuk t3code
- Kerjakan per fase sesuai `docs/05-EXECUTION-PLAN.md`.
- Setiap selesai 1 fase: jalankan migrasi/build/test terkait, pastikan tidak ada breaking change pada kontrak di `docs/02-DATABASE.md` dan `docs/03-API-CONTRACT.md`.
- Jika ada ambiguitas skema atau endpoint, rujuk ke `docs/` terlebih dahulu sebelum mengubah kontrak.