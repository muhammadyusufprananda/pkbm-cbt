param(
    [switch]$Stop
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$PgBin = Join-Path $env:USERPROFILE "tools\pgsql\bin"
$PgData = Join-Path $env:USERPROFILE "tools\pgdata"
$PgLog = Join-Path $env:USERPROFILE "tools\postgres.log"
$GoExe = Join-Path $env:USERPROFILE "tools\go\bin\go.exe"

if ($Stop) {
    Write-Host "Menghentikan server lokal PKBM CBT..."
    Get-Process -Name "pkbm-api" -ErrorAction SilentlyContinue | Stop-Process -Force
    if (Test-Path (Join-Path $PgBin "pg_ctl.exe")) {
        & (Join-Path $PgBin "pg_ctl.exe") -D $PgData stop -m fast 2>$null
    }
    Write-Host "Selesai."
    exit 0
}

if (!(Test-Path (Join-Path $PgBin "pg_ctl.exe"))) {
    Write-Error "PostgreSQL tidak ditemukan di $PgBin"
}
if (!(Test-Path $GoExe)) {
    Write-Error "Go tidak ditemukan di $GoExe"
}

$env:Path = "$(Join-Path $env:USERPROFILE 'tools\go\bin');$PgBin;$env:Path"

# 1. Start PostgreSQL if not running
$pgRunning = & (Join-Path $PgBin "pg_isready.exe") -h localhost -p 5432 2>$null
if ($LASTEXITCODE -ne 0) {
    Write-Host "[1/4] Menyalakan PostgreSQL 17..."
    & (Join-Path $PgBin "pg_ctl.exe") -D $PgData -l $PgLog -o "-p 5432" start | Out-Null
    Start-Sleep -Seconds 2
} else {
    Write-Host "[1/4] PostgreSQL sudah berjalan."
}

# 2. Run migrations
Write-Host "[2/4] Menjalankan migrasi database..."
Push-Location (Join-Path $Root "backend")
& $GoExe run ./cmd/migrate -dir up -path ./migrations
if ($LASTEXITCODE -ne 0) { Pop-Location; exit 1 }

# 3. Build & start Go API in separate window
Write-Host "[3/4] Menjalankan Go API (:8080)..."
New-Item -ItemType Directory -Force -Path (Join-Path $Root "backend\bin") | Out-Null
$ApiExe = Join-Path $Root "backend\bin\pkbm-api.exe"
& $GoExe build -o $ApiExe ./cmd/api
Pop-Location
if ($LASTEXITCODE -ne 0) { exit 1 }

Start-Process -FilePath $ApiExe -WorkingDirectory (Join-Path $Root "backend")

# 4. Start Vite dev server
Write-Host "[4/4] Menjalankan Frontend Vite (http://localhost:5173)..."
Write-Host "Login awal: identifier = admin | PIN = admin123"
Write-Host "Tekan Ctrl+C untuk menutup Vite, lalu jalankan '.\dev.ps1 -Stop' untuk mematikan API & PostgreSQL."
Push-Location (Join-Path $Root "web")
npm.cmd run dev
Pop-Location
