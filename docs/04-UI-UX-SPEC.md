# UI/UX Spec — PKBM CBT (Desktop-First, Monochrome)

## Prinsip Desain
- **Nuansa:** Monokrom minimalis ala `shadcn/ui` + Tailwind CSS (kontras tinggi, minim dekorasi).
- **Target:** Desktop/laptop (tidak mengoptimalkan *mobile* / *bottom bar*).
- **Aksesibilitas:** Font dapat diubah (`A-`, `A`, `A+`), tombol aksi jelas, indikator status jaringan & penyimpanan selalu terlihat.

## 1. Halaman Login (`/login`)
- Card terpusat di tengah layar.
- Field: `Nomor Peserta / NISN` dan `PIN / Kata Sandi` (tanpa registrasi mandiri / OAuth).
- Tombol utama: `Masuk ke Ujian`.
- Catatan: informasi browser desktop & bantuan reset PIN ke admin/tutor.
- Redirect setelah login: `admin`/`tutor` -> `/admin`, `student` -> `/student`.

## 2. Portal Peserta (`/student`)
- **Top Bar:** Logo PKBM CBT, nama peserta, NISN, jenjang (`Paket A/B/C`), dan tombol Keluar.
- **Daftar Ujian Tersedia:** Kartu/tabel ujian `published` atau `closed` sesuai jenjang peserta.
  - Menampilkan kode & judul ujian, mapel, durasi, jadwal (`open_at` – `close_at`), status (`Tersedia`, `Sedang Dikerjakan`, `Selesai`, `Belum Dibuka`, `Berakhir`).
  - Badge jika ujian membutuhkan Token atau Browser Ujian Khusus (`requires_exam_browser`).
  - Aksi: tombol `Mulai Ujian` (membuka modal input Token bila `requires_token = true`), `Lanjutkan Ujian` (jika attempt `in_progress`), atau tampilkan nilai akhir jika hasil sudah dipublikasikan (`results_published = true`).

## 3. Dashboard Admin & Tutor (`/admin`, `/tutor`)
- **Sidebar:** `Ringkasan`, `Bank Soal`, `Jadwal`, `Koreksi` (placeholder fitur esai fase lanjutan), `Peserta` (khusus `admin`).
- **KPI Cards:** Total peserta (rincian Paket A/B/C), jumlah soal (rincian Paket A/B/C), ujian aktif/mendatang, dan **Rekap Pelanggaran** (total event pelanggaran / attempt terdampak pada MVP PG-only).
- **Tabel Ujian:** Filter Paket A/B/C & status (`draft`, `published`, `closed`), kolom kode ujian, aksi edit jadwal/token, `requires_exam_browser`, publikasi hasil (`admin`), monitoring attempt & event log, dan export CSV (`admin`).
- **Import CSV Peserta:** Upload file + pratinjau hasil & error per baris (`row`, `identifier`, `reason`), plus reset PIN peserta.

## 4. Layar Ujian Split-Screen (`/exam/:attemptId`)
- **Top Bar:** Judul mapel & paket, badge koneksi (`Terkoneksi` / `Offline`), status `Tersimpan` / `Menyimpan...`, timer hitung mundur dari server, identitas peserta.
- **Panel Kiri (Soal):** Nomor soal, kontrol `A-` / `A` / `A+`, teks & gambar terkompres, opsi PG A–D/E dengan area klik besar, checkbox `Ragu-ragu`, tombol `Sebelumnya` & `Selanjutnya`.
- **Panel Kanan (Navigasi):** Grid nomor soal (`Terjawab`, `Belum`, `Ragu-ragu`, nomor aktif) + tombol `Selesaikan Ujian`.

## 5. State Kritis & Auto-Save
- **Debounce Sync:** Setiap klik opsi/ragu-ragu simpan ke `localStorage` dulu, lalu `PATCH /api/v1/attempts/:attemptId/answers` (debounce ~1-2 detik).
- **Offline Queue:** Saat `network_offline`, antrekan mutasi di `localStorage`; saat `network_online`, *flush* berurutan lalu sinkronkan `server_remaining_sec`.
- **Modal Submit:** Tampilkan ringkasan jumlah soal terjawab, ragu-ragu, dan kosong sebelum memanggil `POST /submit`.
- **Peringatan Fokus:** Tampilkan banner/modal ringan saat `window_blur` atau `window_minimize` (tanpa auto-submit otomatis di MVP).