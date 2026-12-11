# Migrating from integer keys to UUID keys

Every primary and foreign key is now a UUID. Ids in URLs, JSON, JWTs, LINE postback
data, cache keys and Meilisearch documents no longer reveal row counts.

The schema is rebuilt from scratch (`database/migrations/001_schema.sql`). Existing data
is copied across with `cli db:import-legacy`. The old database is never changed by the
import; it is kept as `money_manager_legacy` until you drop it.

## What the new server does with an old database

The server and the migrator refuse to run on an integer-key database. They fail with:

    legacy integer-ID database detected; follow docs/UUID_MIGRATION.md

This happens before anything is created or applied, with or without `AUTO_MIGRATE`, so
an image that updates itself cannot build the UUID schema on top of the old tables. The
check looks for the old migration names in `schema_migrations` and for an integer
`users.id`.

## Before you start

- Run v2.2.0 first and let it start once, so the old database has every migration up to
  `015_user_chat_menu.sql`. The import checks this and refuses an older database. The old
  database has no `notes` table (notes came with the UUID release); that is expected.
- Turn off any automatic image updates (for example Watchtower) until the steps below are
  done, so the new image is not started against the old database.
- Plan for downtime while the app is stopped (the import runs with the app down).
- Keep the old image tag available for rollback (`docker image ls ghcr.io/...`).
- Use the compose service names below. Containers are `lmm-postgres` and `lmm-app`.

Set the database user and name from `.env` if they differ from the defaults.

## Steps (production)

1. **Stop the app** so nothing writes while you migrate. Stop the backup job too, since
   an open connection blocks the rename.

   ```bash
   docker compose stop app
   docker compose stop backup 2>/dev/null || true
   ```

2. **Back up the database** (custom format, restorable with `pg_restore`):

   ```bash
   mkdir -p backups
   DUMP="backups/money_manager_pre_uuid_$(date -u +%Y%m%d_%H%M%S).dump"
   docker compose exec -T postgres pg_dump -U postgres -Fc money_manager > "$DUMP"
   docker compose exec -T postgres pg_restore --list < "$DUMP" > /dev/null && echo "backup OK"
   ```

   Do not continue unless the last line says `backup OK`.

3. **Stop the database's other connections and rename it** (the old data stays intact
   under the new name):

   ```bash
   docker compose exec -T postgres psql -U postgres -d postgres -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'money_manager' AND pid <> pg_backend_pid();"
   docker compose exec -T postgres psql -U postgres -d postgres -c "ALTER DATABASE money_manager RENAME TO money_manager_legacy;"
   docker compose exec -T postgres psql -U postgres -d postgres -c "CREATE DATABASE money_manager;"
   ```

4. **Create the new schema** with the new image, without starting the app. The migrator
   refuses if it sees the legacy schema, which must not happen here because the new
   database is empty:

   ```bash
   docker compose pull app
   docker compose run --rm app /app/cli migrate up
   ```

   Expect `Applied migration: 001_schema.sql`.

5. **Import the legacy data** into the new database. Run it inside the app container so
   it uses the same network and settings. The source DSN points at `money_manager_legacy`;
   `sh -c` expands the password from the container's environment:

   ```bash
   docker compose run --rm app sh -c 'exec /app/cli db:import-legacy --source-dsn "host=postgres port=5432 user=$DB_USER password=$DB_PASSWORD dbname=money_manager_legacy sslmode=disable"'
   ```

   The import runs in one transaction on the new database. It refuses to start if the new
   database already has users or transactions, so it is safe to re-run after a failure
   (nothing is committed). It prints a count per table, where `source` is the legacy row
   count and `imported + reused` must match it. It never writes to the legacy database.

   The app reads `DB_USER` and `DB_PASSWORD` from `.env`. If `.env` leaves them unset, use
   `user=postgres password=postgres` in the DSN instead.

   To run it again, drop and recreate `money_manager` (step 3) first, or the import
   refuses.

6. **Start the app** on the new schema:

   ```bash
   docker compose up -d app
   ```

   Startup seeds the reference data again, which is idempotent.

7. **Rebuild the search index.** Old Meilisearch documents use integer ids, so the
   command clears the transactions index and rebuilds it from PostgreSQL:

   ```bash
   docker compose exec app /app/cli search:reindex
   ```

8. **Clear the old cache** (optional but recommended). Redis holds only derived data; old
   keys would expire on their own:

   ```bash
   docker compose exec redis sh -c 'if [ -n "$REDIS_PASSWORD" ]; then redis-cli -a "$REDIS_PASSWORD" --no-auth-warning FLUSHDB; else redis-cli FLUSHDB; fi'
   ```

9. **Check**:
   - Sign in on the web app and the LINE bot. Old web sessions get a 401 and the app
     signs the user in again through LINE automatically. Expect this once per device.
   - Open a few transactions, ledgers, debts and notes and compare them with the old data.
   - Search for a transaction and confirm the results.
   - `docker compose logs app | grep -i error` shows nothing new.
   - LINE cards sent before the switch use old numeric ids. Tapping one does nothing
     (no error), so those old cards are not usable. Anything you need, use the app.

10. **Restart the backup job** when you are satisfied:

    ```bash
    docker compose --profile backup up -d backup
    ```

11. **Keep `money_manager_legacy` for a while** (at least one backup cycle). When you are
    sure the migration is good, drop it:

    ```bash
    docker compose exec -T postgres psql -U postgres -d postgres -c "DROP DATABASE money_manager_legacy;"
    ```

## Rollback

Until you drop `money_manager_legacy`, you can go back:

```bash
docker compose stop app
docker compose exec -T postgres psql -U postgres -d postgres -c "ALTER DATABASE money_manager RENAME TO money_manager_uuid;"
docker compose exec -T postgres psql -U postgres -d postgres -c "ALTER DATABASE money_manager_legacy RENAME TO money_manager;"
# start the previous image tag, then keep money_manager_uuid until you decide what to do with it
```

## What changed for clients

- JSON ids (`id`, `user_id`, `category_id`, `ledger_id`, `debt_id`, `tx_id`,
  `active_ledger_id`, `line_ledger_id`, `currency_id`, `language_id`) are UUID strings
  such as `"0190f3a2-6d1c-7b2e-9a4f-3c1d2e5f6a7b"`. They were numbers before.
- Path parameters take UUIDs. A malformed id returns `404`, the same as a missing record.
  `category_id` in a query string that is not a UUID still returns `400`.
- JWT `uid` claim is a UUID string. Tokens issued before the migration are rejected with
  `401`.
- Search results use UUIDs for `id` and `category_id`.
- LINE postback data carries UUID strings. Postbacks with numeric ids are ignored.

## Notes for operators

- The migration needs a PostgreSQL 16 server (`gen_random_uuid()` is built in from 13).
- The import is the only step that moves data. Migration 001 is a plain schema with no
  data changes, so `migrate up` on the new database is always safe.
- Keep the backup file from step 2. It is the only copy of the old data in its original
  form if something goes wrong after the legacy database is dropped.
