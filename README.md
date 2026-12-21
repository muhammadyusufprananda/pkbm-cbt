# PKBM CBT — Sistem Ujian Berbasis Komputer (MVP)

Sistem ujian berbasis komputer (*single-tenant*, *desktop-first*) untuk pendidikan kesetaraan **Paket A, B, dan C** menggunakan **Go API**, **PostgreSQL**, dan **React + TypeScript + Tailwind CSS (`shadcn/ui`)**.

## Struktur Monorepo
- `backend/` — Go API (`chi`, `pgx/v5`, `goose`, `validator/v10`), migrasi SQL, dan integrasi test.
- `web/` — Frontend React + Vite + TypeScript + Tailwind CSS monokrom.
- `deploy/` — `docker-compose.yml`, `Caddyfile`, `Dockerfile.caddy`, `backup.sh`, dan `RESTORE.md`.
- `docs/` — PRD, skema DB, kontrak API, spesifikasi UI/UX, execution plan, dan spec Browser Ujian Desktop.

## Akun Bawaan (Seed Awal)
- **Identifier:** `admin`
- **PIN:** `admin123`
*(Segera ubah PIN setelah login pertama di produksi.)*

## Menjalankan Secara Lokal (Windows / Dev)
1. Salin `.env.example` ke `.env` bila perlu penyesuaian konfigurasi.
2. Pastikan PostgreSQL berjalan pada port `5432` dengan database `pkbm_cbt` dan role `pkbm`.
3. Jalankan migrasi dan backend API:
   ```powershell
   cd backend
   go run ./cmd/migrate -dir up -path ./migrations
   go run ./cmd/api
   ```
4. Jalankan frontend web di terminal terpisah:
   ```powershell
   cd web
   npm.cmd run dev
   ```
5. Buka `http://localhost:5173`.

## Pengujian Backend
```powershell
cd backend
go test -count=1 -v ./...
```

## Deployment 1 VPS (Docker Compose)
```bash
cp .env.example .env
# Edit .env (DATABASE_URL, EXAM_BROWSER_SECRET, SITE_ADDRESS, COOKIE_SECURE=true)
docker compose -f deploy/docker-compose.yml up -d --build
```
Lihat [deploy/RESTORE.md](deploy/RESTORE.md) untuk jadwal backup harian (`cron`) dan prosedur *restore*.
