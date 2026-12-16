#!/bin/sh
# Daily PostgreSQL backup, run by the `backup` service in compose.prod.yml.
#
# Writes /backups/habit_shaper-YYYY-MM-DD_HHMM.sql.gz once a day (the first
# one right after start, so a fresh deployment is covered immediately) and
# deletes dumps older than BACKUP_KEEP_DAYS. Restoring is described in
# docs/05-deployment.md.
set -eu

keep="${BACKUP_KEEP_DAYS:-14}"

while true; do
  stamp="$(date -u +%Y-%m-%d_%H%M)"
  file="/backups/${PGDATABASE}-${stamp}.sql.gz"
  tmp="${file}.partial"

  # Dump to a temporary name and rename only on success, so a failed or
  # interrupted dump never looks like a valid backup.
  if pg_dump --no-owner --no-privileges | gzip > "$tmp"; then
    mv "$tmp" "$file"
    echo "backup: wrote $file ($(du -h "$file" | cut -f1))"
  else
    rm -f "$tmp"
    echo "backup: FAILED at $stamp" >&2
  fi

  find /backups -name "${PGDATABASE}-*.sql.gz" -mtime "+${keep}" -print -delete
  sleep 86400
done
