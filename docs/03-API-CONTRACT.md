# API Contract — PKBM CBT (MVP)

## 0. Konvensi Global
- **Base Path:** `/api/v1` (kecuali `/healthz`).
- **Autentikasi:** Cookie `pkbm_session` (`HttpOnly; SameSite=Lax; Path=/`, ditambah `Secure` saat HTTPS/production) berisi token acak yang di-hash (SHA-256) dan dicocokkan ke tabel `sessions`.
- **Format Error Konsisten:**
  ```json
  {
    "error": {
      "code": "VALIDATION_ERROR",
      "message": "Data input tidak valid",
      "details": {}
    }
  }
  ```
- **Kode Error Umum:** `UNAUTHORIZED` (401), `FORBIDDEN` (403), `BROWSER_REQUIRED` (403), `NOT_FOUND` (404), `CONFLICT` (409), `VALIDATION_ERROR` (422), `RATE_LIMITED` (429), `TOKEN_INVALID` (403), `EXAM_NOT_OPEN` (403), `ATTEMPT_ALREADY_SUBMITTED` (409), `INTERNAL_ERROR` (500).
- **Pagination Standar:** Query `?page=1&limit=20` dengan response `{ "items": [...], "meta": { "page": 1, "limit": 20, "total": 100 } }`.

---

## 1. Health Check
### `GET /healthz`
- Publik, mengecek koneksi DB.
- Response `200`: `{"status":"ok","db":"ok"}`

---

## 2. Auth
### `POST /api/v1/auth/login`
- Rate limit per IP + identifier (mis. maks 5 percobaan gagal per 5 menit -> `429 RATE_LIMITED`).
- Request: `{"identifier":"30812495","pin":"123456","client_mode":"web"}`
- Validasi: `user.is_active == true`, password/PIN cocok.
- Response `200` (+ Set-Cookie `pkbm_session`):
  ```json
  {
    "user": {
      "id": "uuid",
      "identifier": "30812495",
      "full_name": "Ahmad Kurniawan",
      "role": "student",
      "program": "C",
      "rombel": "C-12A"
    }
  }
  ```

### `POST /api/v1/auth/logout`
- Auth required. Menandai `sessions.revoked_at = NOW()` dan menghapus cookie `pkbm_session`.
- Response `200`: `{"logged_out":true}`

### `GET /api/v1/auth/me`
- Auth required. Mengembalikan profil user yang sedang login.
- Response `200`: `{"user": {...}}`

---

## 3. Admin — Manajemen Peserta & Akun
*(Role: `admin`)*

### `GET /api/v1/admin/users`
- Query: `role`, `program`, `is_active`, `search`, `page`, `limit`.
- Response `200`: `{"items":[...],"meta":{...}}`

### `POST /api/v1/admin/users`
- Request: `{"identifier":"30812496","full_name":"Siti Aminah","pin":"654321","role":"student","program":"B","rombel":"B-9A"}`
- Validasi: `program` wajib jika `role == "student"`.
- Response `201`: `{"user":{...}}`

### `PATCH /api/v1/admin/users/:userId`
- Request: `{"full_name":"...","program":"B","rombel":"B-9B","is_active":true}`
- Response `200`: `{"user":{...}}`

### `POST /api/v1/admin/users/:userId/reset-pin`
- Request: `{"new_pin":"123456"}` (opsional; jika kosong, generate 6 digit acak dan kembalikan sekali di response).
- Mencabut sesi aktif user jika perlu atau membiarkan login ulang dengan PIN baru.
- Response `200`: `{"user_id":"uuid","temporary_pin":"123456"}`

### `POST /api/v1/admin/users/import-csv`
- Content-Type: `multipart/form-data`, field `file` (CSV dengan header: `identifier,full_name,pin,role,program,rombel`).
- Memvalidasi tiap baris secara independen (duplikasi `identifier` di DB atau dalam file, format role/program tidak valid, PIN kosong).
- Baris valid langsung di-insert dalam transaksi/batch aman; baris invalid dilaporkan tanpa menggagalkan baris valid.
- Response `200`:
  ```json
  {
    "total_rows": 50,
    "inserted": 48,
    "skipped": 2,
    "errors": [
      {"row": 5, "identifier": "30812495", "reason": "identifier sudah terdaftar"},
      {"row": 12, "identifier": "", "reason": "identifier wajib diisi"}
    ]
  }
  ```

---

## 4. Admin & Tutor — Bank Soal PG & Media
*(Role: `admin`, `tutor`)*

### `GET /api/v1/questions`
- Query: `program`, `subject`, `is_archived` (default `false`), `search`, `page`, `limit`.
- Response `200`: `{"items":[...],"meta":{...}}` (menyertakan `correct_option` untuk admin/tutor).

### `POST /api/v1/questions`
- Request:
  ```json
  {
    "program": "C",
    "subject": "Matematika",
    "prompt": "Diketahui suatu barisan aritmetika...",
    "media_path": "questions/2026/12/uuid.jpg",
    "options": [
      {"key": "A", "text": "56"},
      {"key": "B", "text": "62"},
      {"key": "C", "text": "65"},
      {"key": "D", "text": "71"}
    ],
    "correct_option": "B",
    "points": 2.5
  }
  ```
- Validasi: minimal 4 opsi (maks 5 opsi `A`–`E`), key unik, `correct_option` harus ada di `options`, `points > 0`.
- Response `201`: `{"question":{...}}`

### `GET /api/v1/questions/:questionId`
- Response `200`: `{"question":{...}}`

### `PATCH /api/v1/questions/:questionId`
- Update field soal PG (tidak memengaruhi snapshot ujian yang sudah dipublikasikan).
- Response `200`: `{"question":{...}}`

### `DELETE /api/v1/questions/:questionId`
- Soft archive: set `is_archived = true`.
- Response `200`: `{"archived":true}`

### `POST /api/v1/media/upload`
- Content-Type: `multipart/form-data`, field `file` (JPG/PNG/GIF/WebP, maks 5 MB).
- Server memvalidasi magic bytes gambar, me-resize jika lebar > 1200px, mengompresi ke JPEG ke volume lokal `MEDIA_ROOT`.
- Response `201`: `{"media_path":"questions/2026/12/uuid.jpg","media_url":"/api/v1/media/questions/2026/12/uuid.jpg"}`

### `GET /api/v1/media/*`
- Auth required (semua role terautentikasi). Menyajikan file gambar dari `MEDIA_ROOT` dengan proteksi path traversal.

---

## 5. Admin & Tutor — Dashboard, Paket Ujian & Hasil
*(Role: `admin`, `tutor`, kecuali ditandai khusus `admin`)*

### `GET /api/v1/dashboard/summary`
- Response `200`:
  ```json
  {
    "students": {"total": 284, "A": 64, "B": 98, "C": 122},
    "questions": {"total": 416, "A": 110, "B": 142, "C": 164},
    "exams": {"total": 12, "active": 3, "upcoming": 4, "closed": 5},
    "violations": {"total_events": 14, "affected_attempts": 6}
  }
  ```

### `GET /api/v1/exams`
- Query: `program`, `status`, `search`, `page`, `limit`.
- Response `200`: `{"items":[...],"meta":{...}}` (tidak mengembalikan `token_hash`, cukup boolean `has_token`).

### `POST /api/v1/exams`
- Request:
  ```json
  {
    "code": "CBT-C01",
    "title": "UAS Matematika Paket C",
    "program": "C",
    "subject": "Matematika",
    "duration_minutes": 90,
    "open_at": "2026-12-22T01:00:00Z",
    "close_at": "2026-12-22T04:00:00Z",
    "token": "PKBMC26",
    "shuffle_questions": true,
    "shuffle_options": true,
    "requires_exam_browser": false,
    "show_result_immediately": false
  }
  ```
- Jika `code` kosong, server men-generate kode unik otomatis (mis. `CBT-C-XXXX`). Jika `token` tidak kosong, disimpan sebagai hash.
- Response `201`: `{"exam":{...}}`

### `GET /api/v1/exams/:examId`
- Mengembalikan detail ujian + daftar soal terpasang (dari `exam_questions`).
- Response `200`: `{"exam":{...},"questions":[...]}`

### `PATCH /api/v1/exams/:examId`
- Mengubah metadata/jadwal/token/flag ujian. Untuk mengubah daftar soal atau isi soal, ujian harus masih `draft`.
- Response `200`: `{"exam":{...}}`

### `PUT /api/v1/exams/:examId/questions`
- Hanya diizinkan saat `status == 'draft'`. Mengganti daftar soal ujian dan menyegarkan snapshot sementara di `exam_questions`.
- Request: `{"items":[{"question_id":"uuid-1","order_no":1,"points_override":null}]}`
- Response `200`: `{"exam_id":"uuid","question_count":40,"max_score":100}`

### `POST /api/v1/exams/:examId/publish`
- Validasi minimal 1 soal terpasang, pastikan snapshot `exam_questions` sinkron dari `questions`, lalu set `status = 'published'`.
- Response `200`: `{"exam":{...}}`

### `POST /api/v1/exams/:examId/close`
- Set `status = 'closed'`.
- Response `200`: `{"exam":{...}}`

### `GET /api/v1/exams/:examId/attempts`
- Mengembalikan daftar attempt peserta pada ujian ini (`student_name`, `identifier`, `rombel`, `status`, `started_at`, `submitted_at`, `violation_count`, `score_total`, `max_score`).
- Response `200`: `{"items":[...],"meta":{...}}`

### `GET /api/v1/exams/:examId/attempts/:attemptId/events`
- Mengembalikan log `exam_events` terurut terbaru lebih dulu.
- Response `200`: `{"items":[...]}`

### `POST /api/v1/exams/:examId/publish-results` *(khusus `admin`)*
- Set `results_published_at = NOW()`.
- Response `200`: `{"exam_id":"uuid","results_published_at":"2026-12-22T05:00:00Z"}`

### `GET /api/v1/exams/:examId/results/export.csv` *(khusus `admin`)*
- Content-Type: `text/csv; charset=utf-8`, header `Content-Disposition: attachment; filename="rekap-<code_or_id>.csv"`.
- Kolom: `identifier,full_name,program,rombel,status,started_at,submitted_at,violation_count,score_total,max_score`.

---

## 6. Portal Peserta (`student`)
### `GET /api/v1/student/exams`
- Role `student`. Menampilkan ujian berstatus `published` atau `closed` milik `program` peserta tersebut.
- Response `200`:
  ```json
  {
    "items": [
      {
        "exam_id": "uuid",
        "code": "CBT-C01",
        "title": "UAS Matematika Paket C",
        "subject": "Matematika",
        "duration_minutes": 90,
        "open_at": "2026-12-22T01:00:00Z",
        "close_at": "2026-12-22T04:00:00Z",
        "requires_token": true,
        "requires_exam_browser": false,
        "exam_status": "published",
        "attempt_id": null,
        "attempt_status": null,
        "results_published": false,
        "score_total": null,
        "max_score": 100
      }
    ]
  }
  ```

### `GET /api/v1/student/attempts/:attemptId/result`
- Role `student`, milik sendiri, dan `status` sudah selesai (`submitted`/`graded`/`expired`).
- `score_total` bernilai `null` jika `show_result_immediately == false` dan `results_published_at == null`.

---

## 7. Mesin Ujian (Core Exam Engine)
*(Role: `student`)*

### `POST /api/v1/exams/:examId/start`
- Request: `{"token": "PKBMC26", "client_platform": "desktop_web"}`
- Validasi & transaksi:
  1. Cek `exams.program == current_user.program`, `exams.status == 'published'`, dan `open_at <= now <= close_at`.
  2. Jika `exams.requires_exam_browser == true`, jalankan guard gate (`BROWSER_REQUIRED` 403).
  3. Jika `exams.token_hash != null`, verifikasi token (`TOKEN_INVALID` 403) — dilewati jika peserta sudah punya attempt `in_progress` untuk resume.
  4. Jika attempt sudah ada: `in_progress` (dan `now < expires_at`) -> resume sesi yang sama; jika `now >= expires_at` -> finalisasi ke `expired`/`graded` dan tolak; jika sudah `submitted`/`graded`/`expired` -> `ATTEMPT_ALREADY_SUBMITTED` (409).
  5. Jika belum ada: buat `exam_attempts` dengan `shuffle_seed`, snapshot soal bila belum ada, kembalikan soal **tanpa `correct_option_snapshot`**.
- Response `200`: `{"attempt_id":"uuid","exam_title":"UAS Matematika Paket C","status":"in_progress","server_now":"2026-12-22T01:05:00Z","expires_at":"2026-12-22T02:35:00Z","remaining_sec":5400,"questions":[{"question_id":"uuid-1","order_no":1,"prompt":"...","media_url":null,"points":2.5,"options":[{"key":"A","text":"2"},{"key":"B","text":"4"}]}],"saved_answers":[{"question_id":"uuid-1","selected_option":"B","is_flagged":false}]}`

### `GET /api/v1/attempts/:attemptId`
- Cek kepemilikan (`attempt.student_id == current_user.id`).
- Jika `exams.requires_exam_browser == true`, jalankan guard gate (`BROWSER_REQUIRED` 403).
- Jika `status == 'in_progress'` dan `now >= expires_at`: trigger auto-grade/expire idempotent dan kembalikan status terkunci.
- Mengembalikan detail attempt + soal terurut sesuai `shuffle_seed` (tanpa kunci jawaban) + `saved_answers` + `remaining_sec`.

### `PATCH /api/v1/attempts/:attemptId/answers`
- Request: `{"question_id":"uuid-1","selected_option":"B","is_flagged":true,"client_updated_at":"2026-12-22T01:10:00Z"}`
- Validasi: kepemilikan, `requires_exam_browser` gate, `question_id` ada di `exam_questions`, `status == 'in_progress'` dan `now < expires_at`.
- Upsert ke `attempt_answers` (`ON CONFLICT (attempt_id, question_id) DO UPDATE`).
- Response `200`: `{"saved":true,"server_remaining_sec":5100}`

### `POST /api/v1/attempts/:attemptId/events`
- Request: `{"event_type":"window_blur","metadata":{"reason":"focus_lost"}}`
- Validasi `event_type` (`heartbeat`, `window_blur`, `window_minimize`, `network_offline`, `network_online`).
- Insert ke `exam_events`; jika `window_blur` atau `window_minimize`, increment `violation_count`.
- Response `200`: `{"recorded":true,"violation_count":2,"warning":true}`

### `POST /api/v1/attempts/:attemptId/submit`
- Transaksi `SELECT ... FOR UPDATE` pada `exam_attempts`: jika sudah `graded`/`submitted`/`expired`, kembalikan hasil terkunci (idempotent).
- Hitung `score_total` dari `attempt_answers` JOIN `exam_questions` (`selected_option == correct_option_snapshot`), set `status = 'graded'`, `submitted_at = LEAST(NOW(), expires_at)`, catat `manual_submitted` atau `auto_submitted` di `exam_events`.
- Response `200`: `{"attempt_id":"uuid","status":"graded","submitted_at":"2026-12-22T02:20:00Z","results_published":false,"score_total":null,"max_score":100}` (isi `score_total` jika `show_result_immediately == true` atau `results_published_at != null`).