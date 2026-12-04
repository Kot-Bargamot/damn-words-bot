## Testing a new build on a copy of the production DB

The production volume `engbot-data` is not modified.

1. Stop the production container. The DB uses WAL, and one Telegram token allows only one running instance.

```bash
docker stop engbot
```

2. Copy the whole volume, including `engbot.db-wal` and `engbot.db-shm`.

```bash
docker volume create engbot-data-test
docker run --rm -v engbot-data:/from -v engbot-data-test:/to alpine \
  sh -c 'cp -a /from/. /to/ && ls -la /to'
```

3. Build the image and run it on the copy. Stop with Ctrl+C.

```bash
docker build -t engbot .
docker run --rm --name engbot-test --env-file .env -v engbot-data-test:/app/data engbot
```

4. Remove the copy and restart the production container.

```bash
docker volume rm engbot-data-test
docker start engbot
```

Notes:

- The bot on the copy also runs pending jobs (including `github_sync`) and calls the LLM. These jobs stay pending in the production DB and will run again later.
- A new image takes effect only after the container is recreated: `docker rm engbot`, then `docker run -d ...` from the run section. `docker start` starts the container from the old image.

## Backups

### Manual backups

Stop the container before a manual backup, because the DB uses WAL. Then copy the volume (see "Testing a new build on a copy of the production DB" above), or copy `engbot.db` together with `engbot.db-wal` and `engbot.db-shm` off the volume.

### Automatic pre-migration backups

Before applying migrations, OpenStore automatically creates a consistent copy of the database with `VACUUM INTO` when both of the following hold:

- the database file already existed before it was opened and contains user tables or the `goose_db_version` table (a missing, empty, or just-created file is not backed up), and
- there are pending migrations: `provider.HasPending` reports them, or, for a legacy database without `goose_db_version`, all embedded migrations are treated as pending.

Backups are stored in a `backups` directory next to the DB file on the same volume, for example `/app/data/backups` on the `engbot-data` volume. The file name format is:

```
engbot-pre-migration-v<version>-<UTC timestamp>.db
```

for example `engbot-pre-migration-v00000-20260102T150405Z.db`, where `<version>` is the current goose migration version zero-padded to 5 digits (a legacy DB without `goose_db_version` is version `0`, i.e. `v00000`) and the timestamp is `20060102T150405Z` UTC.

Only the latest pre-migration backup is kept. After a new backup is created, older files matching `engbot-pre-migration-*.db` in the backups directory are removed. Other files in the backups directory are not touched. Copies the user wants to keep must be moved elsewhere or renamed so they do not match `engbot-pre-migration-*.db`.

Leftover `*.db.tmp` files from an interrupted backup are removed automatically at the next backup. Cleanup problems (for example, a failure to remove an old backup or to read the backups directory) are logged as warnings and do not block startup.

If the backup fails, the app does not start and does not migrate: `OpenStore` returns an error containing the backup path, and `provider.Up` is not run.

To restore from a backup:

1. Stop the container.

```bash
docker stop engbot
```

2. List the backups and copy the chosen one over the DB file. The file must be named `engbot.db` and owned by the container user (uid 10001). Remove the old `-wal` and `-shm` files.

```bash
docker run --rm -v engbot-data:/data alpine ls -la /data/backups
docker run --rm -v engbot-data:/data alpine \
  sh -c 'cp /data/backups/<backup file>.db /data/engbot.db && rm -f /data/engbot.db-wal /data/engbot.db-shm && chown 10001 /data/engbot.db && ls -la /data'
```

3. Start the container. A backup holds the state before the migration, so a new image applies the pending migrations again. To go back to the old schema, recreate the container from the previous image (`docker rm engbot`, then `docker run -d ...` from the run section). `docker start` reuses the image of the existing container.

```bash
docker start engbot
docker logs --tail 50 engbot
```
