# engbot — a Telegram language practice bot

Personal Go bot: turns submitted words, phrases, and texts into conversational learning units, maintains a grammar base in GitHub via `#grammar` notes, and runs short reproduction drills with spaced repetition.

The language model is [Groq](https://console.groq.com/docs/structured-outputs) (default `openai/gpt-oss-120b` in strict JSON schema mode).

Proxy is optional and configured **for the whole container**: `PROXY_URL` is expanded into standard `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`; all outbound requests go through it — Telegram, Groq, GitHub, and at build time — Go module downloads.

## Run

```bash
docker build -t engbot .
```

Without compose:

```bash
docker run -d \
  --name engbot \
  --env-file .env \
  --restart unless-stopped \
  -v engbot-data:/app/data \
  engbot

docker build --build-arg HTTPS_PROXY=$PROXY_URL --build-arg HTTP_PROXY=$PROXY_URL -t engbot .
docker run -d --name engbot --restart unless-stopped --env-file .env -v engbot-data:/app/data engbot
```

Without Docker (Go 1.27+) proxy is set via regular `HTTPS_PROXY`:

```bash
set -a; . ./.env; set +a
HTTPS_PROXY=$PROXY_URL go build -o engbot ./cmd/engbot && HTTPS_PROXY=$PROXY_URL ./engbot
```

## Environment variables

| Variable | Required | Purpose |
|---|---|---|
| `TELEGRAM_BOT_TOKEN` | yes | token from @BotFather |
| `GROQ_API_KEY` | yes | key from console.groq.com |
| `PROXY_URL` | no | proxy for the whole container (`http`, `https`, `socks5`, `socks5h`; login/password in URL) |
| `ALLOWED_USER_ID` | yes | the only Telegram user ID allowed to use the bot |
| `GITHUB_REPO` | yes | public repository `owner/name` |
| `GITHUB_TOKEN` | for write | without it grammar is stored locally only |
| `GITHUB_BRANCH` | no | default `main` |
| `GROQ_MODEL` | no | default `openai/gpt-oss-120b` |
| `GROQ_RESPONSE_FORMAT` | no | `strict` (default), `best_effort` or `json_object` — for models without strict schema support |
| others | no | see `.env.example` |

For `socks5h` DNS names are resolved on the proxy side — useful if local DNS blocks API addresses. If `HTTPS_PROXY`/`HTTP_PROXY` are passed to the container explicitly, they take precedence over `PROXY_URL`; `NO_PROXY` defaults to `localhost,127.0.0.1,::1`.

Groq strict JSON schema mode is not supported by all models. If you change the model and get 400 errors — set `GROQ_RESPONSE_FORMAT=json_object`: the schema goes into the instruction, but the response is still validated by the bot.

## Usage

- Any message — lexicon: the bot extracts up to 7 conversational expressions (buttons "View", "Cancel addition").
- `#grammar …` — grammar note → `grammar/<topic>.md` in the repository. The bot takes rules only from the note; on conflict it asks: replace, save as clarification, or cancel.
- `/train` or "Train" — 5 exercises (every second one combined with learned grammar) and a mini-dialogue. During training, plain text is an answer; add lexicon via `/add …`.
- Buttons: "Hint", "Show answer", "Skip", "Details", "Disagree" (disputed grading does not affect the schedule), "Finish".
- `/progress`, `/grammar`, `/stop`, `/help`.

## Privacy and sources

- Original messages are **not stored** in the DB, queues, or logs. Only derived data (expressions, meanings, rule points, check results) and a reference to the message are stored: `chat_id`, `message_id`, URL.
- Training answer texts are not stored either; mini-dialogue text lives only in memory.
- The repository has no `sources/` directory: in the "Sources" section of each document — links to Telegram messages.
- **Telegram limitation:** personal chat messages with the bot have no clickable links. In this case the bot saves the identifiers and writes "direct link not available", it does not create fake URLs. If you need working links — add the bot to your private supergroup (disable privacy mode at @BotFather: `/setprivacy` → Disable) and write there: links will be like `https://t.me/c/<id>/<msg>`.
- The model receives the message text for processing; storage conditions on Groq's side are governed by Groq API terms, not this application.

## Reliability

- If Groq is unavailable before extraction — the bot honestly says the material was not saved and asks to send it again (the text is not queued — because original messages must not be stored).
- GitHub sync runs from a queue with retries; training works from the local grammar copy.
- If a file in GitHub is changed manually, the bot will not silently overwrite it — it offers a "Overwrite with bot version" button.
- After restart the bot offers to continue an unfinished training with a new exercise.
- Backup — SQLite file (`/app/data/engbot.db`, including `-wal`), e.g.: `sqlite3 engbot.db ".backup backup.db"`. Restore — place the file back into the data volume.

## Architecture

| File | Contents |
|---|---|
| `cmd/engbot/main.go`, `internal/config/config.go` | startup, environment variables |
| `docker-entrypoint.sh` | `PROXY_URL` → proxy for the whole container |
| `internal/telegram/telegram.go` | Bot API, shared HTTP client with proxy from env, message links |
| `internal/llm/groq.go` | Groq client: structured outputs, retries, 429/`retry-after`, repair of invalid responses |
| `internal/llm/llm.go` | prompts (version `PromptVersion`), JSON schemas and validation |
| `internal/store/store.go` | SQLite: schema and queries |
| `internal/srs/srs.go` | interval ladder and result classification |
| `internal/bot/grammar.go`, `internal/github/github.go` | point merging, Markdown, write via GitHub Contents API |
| `internal/bot/bot.go`, `internal/bot/train.go`, `internal/bot/progress.go` | dialogue logic |

The model does not receive tokens or access to SQL/GitHub: it returns JSON, and Go code validates it and decides what to save.

Tests: `go test ./...` (intervals, classification, links, grammar, no source text in DB, proxy from env for Telegram, Groq and GitHub, schema compatibility with Groq strict mode).