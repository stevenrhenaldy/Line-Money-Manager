#!/usr/bin/env bash
set -euo pipefail

# Load .env if present (safely handles unquoted spaces/special characters)
if [ -f .env ]; then
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
      ''|\#*) continue ;;
    esac
    key="${line%%=*}"
    val="${line#*=}"
    val="${val#\"}"
    val="${val%\"}"
    val="${val#\'}"
    val="${val%\'}"
    if [ -z "${!key+x}" ]; then
      export "$key=$val"
    fi
  done < .env
fi

# Backups hold everything users saved, so only the owner may read them.
umask 077
BACKUP_DIR="./backups"
mkdir -p "$BACKUP_DIR"

TIMESTAMP="$(date -u +%Y%m%d_%H%M%S)"
OUT_FILE="${BACKUP_DIR}/money_manager_${TIMESTAMP}.sql.gz"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-14}"

cleanup_on_error() {
  rm -f "$OUT_FILE"
}
trap cleanup_on_error ERR

docker compose exec -T postgres pg_dump \
  -U "${DB_USER:-postgres}" \
  -d "${DB_NAME:-money_manager}" \
  --no-owner --no-acl | gzip > "$OUT_FILE"

if [ ! -s "$OUT_FILE" ]; then
  echo "Error: backup file is empty: $OUT_FILE" >&2
  rm -f "$OUT_FILE"
  exit 1
fi

find "$BACKUP_DIR" -maxdepth 1 -type f -name 'money_manager_*.sql.gz' -mtime +"$RETENTION_DAYS" -delete

trap - ERR
echo "Backup created: $OUT_FILE ($(wc -c < "$OUT_FILE") bytes)"

# Photos come after the dump, so every photo in the dump has its file.
if [ -z "$(docker compose ps -q app)" ]; then
  echo "Photos were not backed up, because the app is not running." >&2
  exit 0
fi
PHOTO_FILE="${BACKUP_DIR}/photos_${TIMESTAMP}.tar.gz"
if ! docker compose exec -T app tar -C /data/photos -czf - . > "$PHOTO_FILE"; then
  rm -f "$PHOTO_FILE"
  echo "Error: the photo backup failed" >&2
  exit 1
fi
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'photos_*.tar.gz' -mtime +"$RETENTION_DAYS" -delete

echo "Photo backup created: $PHOTO_FILE ($(wc -c < "$PHOTO_FILE") bytes)"
