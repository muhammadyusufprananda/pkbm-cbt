# PRD — PKBM CBT (MVP Single-Tenant, Desktop-First)

## 1. Latar Belakang
PKBM membutuhkan sistem Computer-Based Test (CBT) mandiri untuk program kesetaraan **Paket A, B, dan C** yang berjalan di **1 VPS** dan diakses melalui **desktop/laptop**. Sistem harus ringan, mudah dioperasikan admin/tutor, tahan gangguan koneksi saat ujian, dan siap diintegrasikan dengan Browser Ujian Desktop di tahap berikutnya.

## 2. Aktor & Hak Akses
- **Admin:** Kelola akun/rombel (Paket A/B/C), import peserta via CSV, reset PIN, kelola jadwal & publikasi hasil, export rekap nilai, pantau log event ujian.
- **Tutor:** Kelola bank soal PG (termasuk gambar terkompres), susun paket ujian, lihat status pengerjaan.
- **Student (Peserta):** Login dengan NISN/Nomor Peserta + PIN, masuk ujian (dengan token jika diwajibkan), mengerjakan soal PG dengan auto-save, submit ujian, melihat hasil jika sudah dipublikasikan.

## 3. User Stories Inti (MVP)
1. **Auth:** Sebagai peserta/tutor/admin, saya dapat login menggunakan NISN/Nomor Peserta + PIN tanpa wajib memiliki email.
2. **Import Peserta:** Sebagai admin, saya dapat mengimpor daftar peserta beserta program (`A`/`B`/`C`) dan rombel dari CSV, serta melihat error baris yang tidak valid.
3. **Bank Soal PG:** Sebagai tutor, saya dapat membuat/mengedit/mengarsipkan soal PG (teks + opsi + kunci + poin + gambar terkompres).
4. **Jadwal & Token:** Sebagai admin/tutor, saya dapat membuat jadwal ujian (`open_at`, `close_at`, durasi, opsional token, acak soal/opsi, flag `requires_exam_browser`).
5. **Mesin Ujian Tahan Gangguan:** Sebagai peserta, jawaban saya tersimpan otomatis ke penyimpanan lokal dan tersinkron ke server; jika refresh atau koneksi putus, saya dapat melanjutkan dengan sisa waktu dari server.
6. **Submit & Auto-Grading:** Saat peserta klik Selesai atau waktu habis, sistem mengunci attempt secara idempotent dan menghitung skor PG berdasarkan akumulasi `points`.
7. **Publikasi & Export:** Sebagai admin, saya dapat menahan hasil ujian sampai siap, lalu mempublikasikannya dan mengekspor rekap nilai ke CSV.
8. **Telemetri Dasar:** Sebagai admin, saya dapat melihat log event (`blur`, `minimize`, `heartbeat`, `submit`) per attempt untuk keperluan pengawasan.

## 4. Acceptance Criteria (Ringkas)
- Login gagal berulang terkena rate limit.
- Peserta tidak dapat melihat kunci jawaban di response API mana pun sebelum/saat ujian.
- Urutan soal & opsi tetap konsisten untuk satu attempt meskipun halaman di-refresh.
- Double-click tombol Selesai atau tabrakan auto-submit tidak menghasilkan skor ganda.
- Jika `requires_exam_browser = true` dan header/token gate tidak terpenuhi, endpoint start/sync mengembalikan `BROWSER_REQUIRED` (403).

## 5. Out-of-Scope (Fase Berikutnya)
- Multi-tenant / SaaS lintas PKBM.
- Soal esai, PG kompleks, audio, atau editor rumus kompleks.
- Multiple attempts / remedial dalam satu `exam_id` yang sama.
- Aplikasi Browser Ujian Desktop (Tauri/Electron/kiosk wrapper).
- Object storage eksternal (S3/MinIO) dan auto-submit otomatis akibat pelanggaran.