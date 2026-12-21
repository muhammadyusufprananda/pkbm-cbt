#!/usr/bin/env bash
set -euo pipefail

# Daily backup script for 1-VPS Docker Compose deployment (PKBM CBT)
# Recommended crontab (run daily at 02:00 WIB):
# 0 2 * * * /opt/pkbm-cbt/deploy/backup.sh >> /var/log/pkbm-cbt-backup.log 2>&1

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
COMPOSE_FILE="${SCRIPT_DIR}/docker-compose.yml"
BACKUP_ROOT="${BACKUP_ROOT:-/var/backups/pkbm-cbt}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"

POSTGRES_USER="${POSTGRES_USER:-pkbm}"
POSTGRES_DB="${POSTGRES_DB:-pkbm_cbt}"

mkdir -p "${BACKUP_ROOT}"

echo "[${STAMP}] Starting PostgreSQL backup..."
docker compose -f "${COMPOSE_FILE}" exec -T postgres \
  pg_dump -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" --clean --if-exists \
  | gzip -9 > "${BACKUP_ROOT}/db-${STAMP}.sql.gz"

echo "[${STAMP}] Starting media_uploads volume backup..."
docker compose -f "${COMPOSE_FILE}" run --rm --no-deps -T \
  -v "${BACKUP_ROOT}:/backup" api \
  tar -czf "/backup/media-${STAMP}.tar.gz" -C /data/media_uploads .

echo "[${STAMP}] Pruning backups older than ${RETENTION_DAYS} days..."
find "${BACKUP_ROOT}" -type f \( -name "db-*.sql.gz" -o -name "media-*.tar.gz" \) -mtime +"${RETENTION_DAYS}" -delete

echo "[${STAMP}] Backup completed."
