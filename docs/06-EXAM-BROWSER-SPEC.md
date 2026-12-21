# Handoff Spec — Browser Ujian Desktop (Fase Berikutnya)

## Tujuan
Mendefinisikan kontrak awal antara **Backend Go (MVP)** dan **Browser Ujian Desktop** (Tauri/Electron/kiosk wrapper) tanpa membangun aplikasi desktop-nya di fase ini.

## Mekanisme Gate (`requires_exam_browser`)
- Saat `exams.requires_exam_browser = false`: akses dari browser desktop biasa diizinkan (untuk *staging*/uji coba).
- Saat `exams.requires_exam_browser = true`: middleware Go memeriksa header verifikasi:
  - `X-Exam-Client`: identifier & versi klien (mis. `pkbm-exam-browser/3.0`).
  - `X-Exam-Client-Timestamp`: Unix timestamp (detik) saat request dibuat (toleransi selisih waktu maksimal ±300 detik terhadap waktu server).
  - `X-Exam-Client-Signature`: hex `HMAC-SHA256` menggunakan `EXAM_BROWSER_SECRET` atas string `"<X-Exam-Client>:<X-Exam-Client-Timestamp>"`.
- Jika header tidak lengkap, timestamp kedaluwarsa, atau signature tidak valid, backend mengembalikan `403 Forbidden` dengan kode `BROWSER_REQUIRED`.
- Jangan mengandalkan `User-Agent` mentah sebagai satu-satunya validasi.

## Kontrak Telemetri ke `POST /api/v1/attempts/:attemptId/events`
- `heartbeat`: ping berkala menjaga status sesi tetap terpantau.
- `window_blur`: kehilangan fokus jendela (misal pindah aplikasi).
- `window_minimize`: jendela di-minimize.
- `network_offline` / `network_online`: transisi konektivitas lokal.
- Payload `metadata` opsional (misal `app_version`, `os`, `reason`).

## Kebijakan MVP vs Lanjutan
- MVP: **log-only + warning** di UI; `violation_count` tampil di dashboard admin.
- Lanjutan: ambang batas eskalasi pengawas + tombol *override* admin untuk *false positive*.