# Database Schema & Integrity Rules — PKBM CBT (MVP)

## 1. Prinsip Desain
- **Engine:** PostgreSQL (single-tenant), migrasi menggunakan `goose`.
- **Primary Key:** `UUID` (atau `BIGSERIAL` untuk tabel append-only seperti `exam_events`).
- **Timestamp:** Selalu `TIMESTAMPTZ` (UTC di aplikasi, konversi zona waktu di UI).
- **Idempotency & Concurrency:** Unique constraint pada relasi kritis + `FOR UPDATE` saat finalisasi skor.

## 2. ENUM Types
- `user_role`: `'admin'`, `'tutor'`, `'student'`
- `program_type`: `'A'`, `'B'`, `'C'`
- `exam_status`: `'draft'`, `'published'`, `'closed'`
- `attempt_status`: `'in_progress'`, `'submitted'`, `'graded'`, `'expired'`

## 3. Tabel Inti

### `users`
- `id` UUID PK
- `identifier` VARCHAR(64) UNIQUE NOT NULL (NISN / nomor peserta / username)
- `password_hash` TEXT NOT NULL (Argon2id atau bcrypt)
- `full_name` VARCHAR(120) NOT NULL
- `role` user_role NOT NULL
- `program` program_type NULL (wajib untuk `student`)
- `rombel` VARCHAR(64) NULL
- `is_active` BOOLEAN NOT NULL DEFAULT TRUE
- `created_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- `updated_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()

### `sessions`
- `id` UUID PK
- `token_hash` VARCHAR(128) UNIQUE NOT NULL
- `user_id` UUID NOT NULL REFERENCES `users(id)` ON DELETE CASCADE
- `client_mode` VARCHAR(24) NOT NULL DEFAULT 'web' (`web` | `exam_browser`)
- `expires_at` TIMESTAMPTZ NOT NULL
- `revoked_at` TIMESTAMPTZ NULL
- `last_seen_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- `created_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()

### `questions`
- `id` UUID PK
- `author_id` UUID NOT NULL REFERENCES `users(id)`
- `program` program_type NOT NULL
- `subject` VARCHAR(80) NOT NULL
- `prompt` TEXT NOT NULL
- `media_path` TEXT NULL (path relatif di volume lokal VPS, hasil kompresi)
- `options_json` JSONB NOT NULL (array `[{"key":"A","text":"..."},{"key":"B","text":"..."}]`)
- `correct_option` VARCHAR(8) NOT NULL
- `points` NUMERIC(6,2) NOT NULL DEFAULT 1 CHECK (points > 0)
- `is_archived` BOOLEAN NOT NULL DEFAULT FALSE
- `created_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- `updated_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()

### `exams`
- `id` UUID PK
- `code` VARCHAR(32) UNIQUE NOT NULL (kode ujian, mis. `CBT-A04`, auto-generate jika kosong)
- `title` VARCHAR(160) NOT NULL
- `program` program_type NOT NULL
- `subject` VARCHAR(80) NOT NULL
- `duration_minutes` INT NOT NULL CHECK (duration_minutes > 0)
- `open_at` TIMESTAMPTZ NOT NULL
- `close_at` TIMESTAMPTZ NOT NULL CHECK (close_at > open_at)
- `token_hash` VARCHAR(128) NULL (NULL = tanpa token)
- `shuffle_questions` BOOLEAN NOT NULL DEFAULT TRUE
- `shuffle_options` BOOLEAN NOT NULL DEFAULT TRUE
- `requires_exam_browser` BOOLEAN NOT NULL DEFAULT FALSE
- `show_result_immediately` BOOLEAN NOT NULL DEFAULT FALSE
- `results_published_at` TIMESTAMPTZ NULL
- `status` exam_status NOT NULL DEFAULT 'draft'
- `created_by` UUID NOT NULL REFERENCES `users(id)`
- `created_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- `updated_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()

### `exam_questions`
- `id` UUID PK
- `exam_id` UUID NOT NULL REFERENCES `exams(id)` ON DELETE CASCADE
- `question_id` UUID NOT NULL REFERENCES `questions(id)`
- `order_no` INT NOT NULL
- `points_override` NUMERIC(6,2) NULL CHECK (points_override IS NULL OR points_override > 0)
- `prompt_snapshot` TEXT NOT NULL
- `media_path_snapshot` TEXT NULL
- `options_snapshot_json` JSONB NOT NULL
- `correct_option_snapshot` VARCHAR(8) NOT NULL
- `points_snapshot` NUMERIC(6,2) NOT NULL
- UNIQUE (`exam_id`, `question_id`)

### `exam_attempts`
- `id` UUID PK
- `exam_id` UUID NOT NULL REFERENCES `exams(id)`
- `student_id` UUID NOT NULL REFERENCES `users(id)`
- `shuffle_seed` BIGINT NOT NULL
- `started_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- `expires_at` TIMESTAMPTZ NOT NULL CHECK (expires_at > started_at)
- `submitted_at` TIMESTAMPTZ NULL
- `status` attempt_status NOT NULL DEFAULT 'in_progress'
- `client_platform` VARCHAR(32) NULL
- `violation_count` INT NOT NULL DEFAULT 0
- `score_total` NUMERIC(8,2) NULL
- `max_score` NUMERIC(8,2) NOT NULL DEFAULT 0
- `created_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- UNIQUE (`exam_id`, `student_id`)

### `attempt_answers`
- `id` UUID PK
- `attempt_id` UUID NOT NULL REFERENCES `exam_attempts(id)` ON DELETE CASCADE
- `question_id` UUID NOT NULL REFERENCES `questions(id)`
- `selected_option` VARCHAR(8) NULL
- `is_flagged` BOOLEAN NOT NULL DEFAULT FALSE
- `client_updated_at` TIMESTAMPTZ NULL
- `updated_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()
- UNIQUE (`attempt_id`, `question_id`)

### `exam_events`
- `id` BIGSERIAL PK
- `attempt_id` UUID NOT NULL REFERENCES `exam_attempts(id)` ON DELETE CASCADE
- `event_type` VARCHAR(32) NOT NULL (`started`, `heartbeat`, `window_blur`, `window_minimize`, `network_offline`, `network_online`, `manual_submitted`, `auto_submitted`)
- `metadata_json` JSONB NULL
- `created_at` TIMESTAMPTZ NOT NULL DEFAULT NOW()

## 4. Indeks Wajib
- `idx_users_role_program` ON `users(role, program)`
- `idx_questions_filter` ON `questions(program, subject, is_archived)`
- `idx_exams_schedule` ON `exams(status, program, open_at, close_at)`
- `idx_attempts_exam_status` ON `exam_attempts(exam_id, status)`
- `idx_events_attempt_time` ON `exam_events(attempt_id, created_at DESC)`

## 5. Aturan Snapshot & Scoring
- Saat ujian dipublikasikan (`status = 'published'`) atau saat `StartAttempt` pertama kali (bila snapshot belum terisi), data soal dari `questions` disalin ke kolom snapshot pada `exam_questions` (`prompt_snapshot`, `media_path_snapshot`, `options_snapshot_json`, `correct_option_snapshot`, `points_snapshot = COALESCE(points_override, questions.points)`).
- Perubahan atau pengarsipan soal pada tabel `questions` setelah ujian dipublikasikan tidak memengaruhi snapshot ujian yang sedang berjalan.
- `max_score` pada `exam_attempts` dihitung dari `SUM(points_snapshot)` seluruh baris `exam_questions` milik `exam_id` terkait.
- `shuffle_seed` (`BIGINT`) dibuat sekali saat baris `exam_attempts` dibuat, dan digunakan sebagai seed PRNG deterministik di backend untuk mengacak urutan soal (jika `shuffle_questions = true`) serta urutan opsi per soal (jika `shuffle_options = true`).
- Meskipun urutan opsi diacak saat dikirim ke peserta, nilai `key` asli tiap opsi (mis. `"A"`, `"B"`, `"C"`, `"D"`, `"E"`) tetap dipertahankan pada payload sehingga pencocokan `attempt_answers.selected_option == exam_questions.correct_option_snapshot` selalu akurat tanpa perlu pemetaan balik.
- Saat `SubmitAttempt` dieksekusi dalam transaksi `SELECT ... FOR UPDATE`, `score_total` dihitung sebagai `SUM(eq.points_snapshot)` untuk setiap jawaban dengan `aa.selected_option = eq.correct_option_snapshot` (tanpa penalti nilai minus).