# Panduan Backup & Restore — PKBM CBT (1 VPS)

## 1. Menjadwalkan Backup Harian (`cron`)
Salin `.env` dari `.env.example`, pastikan Docker Compose sudah berjalan, lalu pasang cron harian:
```bash
chmod +x /opt/pkbm-cbt/deploy/backup.sh
crontab -e
```
Tambahkan baris berikut (jalan tiap pukul 02:00):
```cron
0 2 * * * /opt/pkbm-cbt/deploy/backup.sh >> /var/log/pkbm-cbt-backup.log 2>&1
```

## 2. Restore Database PostgreSQL
1. Hentikan sementara container `api` agar tidak ada koneksi aktif saat restore:
   ```bash
   docker compose -f deploy/docker-compose.yml stop api
   ```
2. Restore file `db-<TIMESTAMP>.sql.gz`:
   ```bash
   gunzip -c /var/backups/pkbm-cbt/db-<TIMESTAMP>.sql.gz | \
     docker compose -f deploy/docker-compose.yml exec -T postgres \
     psql -U pkbm -d pkbm_cbt
   ```
3. Jalankan kembali `api`:
   ```bash
   docker compose -f deploy/docker-compose.yml start api
   ```

## 3. Restore Media Soal (`media_uploads`)
```bash
docker compose -f deploy/docker-compose.yml run --rm --no-deps \
  -v /var/backups/pkbm-cbt:/backup api \
  sh -c "rm -rf /data/media_uploads/* && tar -xzf /backup/media-<TIMESTAMP>.tar.gz -C /data/media_uploads"
```

## 4. Uji Verifikasi Pasca-Restore
```bash
curl -fsS http://localhost/healthz
```
Pastikan mengembalikan `{"db":"ok","status":"ok"}` serta soal bergambar dan rekap nilai tampil normal di dashboard.
