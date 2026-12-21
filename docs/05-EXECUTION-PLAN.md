# Execution Plan — PKBM CBT (t3code)

## Fase 0 — Fondasi Repo & Infra
- Siapkan monorepo (`backend/`, `web/`, `docs/`, `deploy/`).
- Susun `docker-compose.yml` (PostgreSQL, Go API, reverse proxy Caddy/Nginx, volume `media_uploads`).
- Buat migrasi awal `goose` sesuai `docs/02-DATABASE.md` + seed 1 akun `admin`.
- Verifikasi: `/healthz` mengembalikan `200` dan migrasi *up/down* bersih.

## Fase 1 — Auth, User & Bank Soal PG
- Implementasi login NISN/PIN, `sessions` di DB, cookie `HttpOnly`, RBAC, dan rate limit dasar.
- Implementasi CSV import peserta + reset PIN.
- Implementasi CRUD bank soal PG + upload & kompresi gambar ke volume lokal.
- Verifikasi: test RBAC, duplikasi NISN saat import, dan akses gambar terkompres.

## Fase 2 — Mesin Ujian & Keamanan Server
- Implementasi CRUD ujian, snapshot soal ke `exam_questions`, token hash opsional, dan middleware `BROWSER_REQUIRED`.
- Implementasi `StartAttempt` (idempotent + deterministic shuffle), `GET /attempts/:id`, `PATCH /answers` (`UPSERT`), `POST /events`, dan `POST /submit` (`FOR UPDATE`).
- Verifikasi: kunci jawaban tidak pernah bocor ke `student`; double-submit & refresh timer konsisten.

## Fase 3 — Frontend Desktop (`web/`)
- Bangun halaman Login, Dashboard Admin/Tutor, dan Exam Split-Screen (`shadcn/ui` monokrom).
- Integrasikan `localStorage` queue, `debounce` auto-save, `A-`/`A`/`A+`, `Ragu-ragu`, dan modal submit.
- Verifikasi: *end-to-end* simulasi terputus koneksi & *resume* sesi.

## Fase 4 — Publikasi, Export & Operasional 1 VPS
- Implementasi `publish-results`, tampilan rekap & `violation_count`, dan `results/export.csv`.
- Pasang cron `pg_dump` harian + backup volume `media_uploads` + panduan *restore* singkat.
- Verifikasi: hasil tetap `null` sebelum publish; export CSV valid; uji *restore* backup.