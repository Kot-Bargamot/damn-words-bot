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
