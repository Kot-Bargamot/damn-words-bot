# Go Code Standards

These rules are mandatory for all code in this project. If a task conflicts with a rule, stop and say so before making changes.

## Working Environment

- Work only inside the project directory. Never read, create, write, copy or delete files outside it.
- Do not use `/tmp`, `/var/tmp`, the home directory or any other external location for files you create or commands you run. The only exception is Go's own build cache and temp directories used internally by `go build` and `go test`.
- If a scratch file is truly needed, put it in `.scratch/` inside the project (it is gitignored) and delete it when done.
- Edit files directly with the edit tool, or `sed -i` on the project file. Do not build a modified copy elsewhere and copy it back.
- To see an old version of a file, use `git show HEAD:path | head -N` or `git diff`. Do not redirect output to a file.
- Do not use shell redirection (`>`, `>>`, `<`) or `$VAR`, `$(...)` and backticks in terminal commands. Use pipes (`|`) and `&&` only.
- Run commands from the project root. Do not use `cd` to leave the project.
- Do not rewrite a whole file to change a few lines. Make targeted edits. If a file looks damaged after an edit, restore it with `git checkout HEAD -- <file>` and redo the change.
- Never touch the `main` or `master` branch: do not switch to it, merge into it, commit to it or push it. Work only on the current feature branch.
- Never read or modify `.env` files, secrets, keys, or the database file.
- Do not run git reset --hard, git clean, git rebase, git stash drop or force-push. Commit only when I ask.
- Go build cache lives inside the project. Run every go command with the cache prefix, as a plain env assignment in front of the command, for example: GOCACHE=/home/kot/PET/engbot/.cache/go-build go test ./... . Use the same prefix for go vet, go build and go mod. Never use the default cache in the home directory, never run go env -w, and do not use $VAR or export (they are forbidden above).


## Project Structure

- `cmd/<app-name>/` — entry point `main.go` only: parse config, wire dependencies, start the app. No business logic here.
- `internal/` — all application code. The Go compiler forbids importing it from other Go modules (outside repositories), but packages inside this project may import each other freely, within the dependency rules below.
- `pkg/` — create it only if I explicitly ask for code meant for external use. By default everything goes to `internal/`.
- One package — one responsibility. Name a package by what it provides, not by what it contains.
- Tests live next to the code in `*_test.go` files.
- Do not create `src/`, `utils/`, `common/`, `helpers/`, `models/` or `types/` as dumping grounds.


## Shared Types

- Shared domain structs (entities, DTOs used by several packages) live in a dedicated package, e.g. `internal/domain` (or `internal/model`).
- That package must not import other project packages. It may be imported by any other package.
- Keep it limited to types, constants and simple methods. No I/O and no business logic.


## Packages and Imports

- Package names: short, lowercase, single word, no underscores or camelCase.
- Do not repeat the package name in identifiers: `user.Service`, not `user.UserService`.
- Import cycles are forbidden. If one appears, the package boundaries are wrong.
- Declare interfaces in the consumer package, not next to the implementation. Keep interfaces small (1–3 methods).
- Accept interfaces, return concrete types.
- Group imports: standard library, then third-party, then project packages, separated by blank lines.
- No dot imports (`import . "pkg"`). No `init()` with logic, except driver registration.


## Naming

- Exported: `PascalCase`; unexported: `camelCase`.
- Acronyms are uppercase: `ID`, `URL`, `HTTP`, `JSON` (`userID`, not `userId`).
- No `Get` prefix for getters: `user.Name()`, not `user.GetName()`.
- One-method interfaces are named after the method with an `-er` suffix: `Reader`, `Closer`.
- Short names are fine in small scopes (`i`, `r`, `ctx`). Otherwise use descriptive names.
- A doc comment on an exported symbol starts with its name.


## Errors

- Always handle errors. Do not assign them to `_` without a comment explaining why.
- Wrap with context: `fmt.Errorf("load user %d: %w", id, err)`. Lowercase text, no trailing period.
- Use `errors.Is` and `errors.As`, never compare error strings.
- Declare domain sentinel errors as `var ErrNotFound = errors.New("not found")`.
- No `panic` in regular code. Allowed only for initialization failures in `main` and in tests.
- Do not both log and return the same error. Log at the top level, return below it.


## Context, Concurrency, Resources

- `context.Context` is the first parameter, named `ctx`. Never store it in structs.
- Every goroutine must have a way to stop (context or done channel). No fire-and-forget goroutines.
- Use `errgroup` for groups of goroutines. Protect shared state with `sync.Mutex`, or prefer passing data through channels.
- The sender closes a channel, never the receiver.
- Close resources with `defer` right after a successful open. Avoid `defer` inside loops over many resources.
- All network and DB calls must have a timeout or be cancellable via context.


## Structs, Functions, Dependencies

- Inject dependencies through constructors `NewX(...)`. No mutable global variables.
- A constructor returns a concrete type, plus an error if initialization can fail.
- Make the zero value useful where possible.
- Keep functions short and focused. More than 4 parameters is a reason to introduce an options struct.
- Avoid naked returns (named results) in long functions.
- Use early returns instead of deep nesting: checks and errors first, main path last.
- Avoid `interface{}` / `any` unless necessary. Prefer generics where they simplify code.


## Config, Logging, Data

- Read configuration once at startup and pass it explicitly. Secrets come only from environment variables, never from code or the repository.
- Log with structured `log/slog`. No `fmt.Println` or `log.Fatal` outside `main`.
- Never log secrets, tokens or personal data.
- SQL queries must be parameterized (`$1`, `?`). No string concatenation.
- Do not expose internal DB structs through the API. Use separate types at layer boundaries.
- The database schema changes only through a new goose migration NNNNN_name.sql in internal/store/migrations (sequential five-digit numbers). Never edit an existing migration. PRAGMAs (journal_mode, busy_timeout) stay in the DSN in code.


## Tests

- Table-driven tests with `t.Run` for different cases.
- Cover both success and failure paths. A test must fail when the behavior breaks.
- Write mocks and stubs against consumer-side interfaces. Do not add heavy mocking frameworks without my approval.
- Tests must be independent and must not call external services.


## Bad Practices to Avoid

- Dumping-ground packages: `utils`, `common`, `helpers`, `base`.
- Global state and singletons.
- Ignored errors, or `panic` instead of returning an error.
- Premature abstractions: an interface with no second implementation or consumer.
- Passing `context` through struct fields or globals.
- Goroutine leaks and unclosed resources.
- Copying structs that contain a `sync.Mutex` by value.
- Empty `if err != nil {}` blocks.
- Magic numbers and strings instead of constants.
- Commented-out code and TODOs without a description.
- Changing public signatures or the directory layout without my request.
- Writing files outside the project directory, including `/tmp`.


# Agent Workflow

1. Before editing, read the affected packages and find existing patterns. Write in the same style.
2. Make the minimal necessary changes. Do not rewrite unrelated code.
3. Do not add new dependencies (`go get`) without my approval.
4. After changes run `gofmt -w` on the files you changed, then `go vet ./...` and `go build ./...`, then `go test ./...` if tests exist. Fix any problems found.
5. Keep every file you create (scratch files, backups, output) inside `.scratch/`. Go may use its default cache and temp directories during `go build` and `go test`; do not touch them manually.
6. Finish with a short report: changed files and the reason for each, assumptions you made, what you did not do, how many entries you added to `docs/REFACTORING.md`, and which entries you marked `[x]` or removed.


## Language

- All code, comments, identifiers, error messages, log messages, commit messages, LLM prompts and user-facing bot texts are written in English.
- Do not translate or edit existing data stored in the database.
- If a task would require changing the language of data shown to the learner in a way not described in the task, stop and ask.


## Refactoring

- Do not refactor code that the task does not cover, even if it breaks the rules above.
- A task may explicitly name entries from `docs/REFACTORING.md` to fix. Such entries are covered by the task: fix only those, then mark them `[x]`.
- When you notice code that should be refactored, do not change it. Append an entry to `docs/REFACTORING.md` (create the file if it does not exist).
- At the start of every task, remove all entries already marked `[x]` from `docs/REFACTORING.md`. Do not edit or remove any other existing entries, except to mark an entry `[x]` when your task fully resolves it.
- Entry format: `N. [ ] path/to/file.go: Symbol — the problem. Suggestion.` Check the file first and do not add a duplicate. Use the next free number after the last entry; do not renumber existing entries.
- Fix a problem immediately only if the task cannot be completed without it. Say so in the final report.


## LLM Code

### Prompts

- Prompts live in the `internal/llm` package. Each LLM call has a name (for example `extract_lexicon`), a system prompt, a user message, a JSON schema and a validator.
- Whenever you change the text of any system prompt, the structure of a user message or a JSON schema, set `PromptVersion` to today's date (`YYYY-MM-DD`). Do not change it for changes that do not affect what the model receives.
- Change only the wording the task asks you to change. Do not "improve", shorten, reorder or translate other parts of a prompt. If you think another part of a prompt is wrong, add an entry to `docs/REFACTORING.md` instead.
- Prompts are written in English (see Language). Examples inside a prompt may contain Russian text only when the Russian is part of the data the model must process.
- User-provided or stored text must always go into the prompt through `wrap()`. Never concatenate it into the system prompt.
- Do not put numeric limits (lengths, counts) in a prompt without defining the same limit as a named constant used by the validator.

### Schemas and validators

- Every LLM call has a JSON schema in `internal/schema` and a validator function that checks the decoded result. A schema alone is not enough.
- When you add or rename a field in a schema, update the Go struct, the prompt description of that field, and the validator in the same change.
- Validators check: required fields are non-empty, enum values are allowed, lengths are within limits, and values that must come from the input (for example an evidence fragment) really appear in it.
- A validator returns an error with a clear lowercase message. It must not silently fix the model output, except for trimming whitespace and cutting lists to the allowed length.

### Tests

- Add table-driven unit tests for every validator: at least one valid case and one case for each rule that makes it fail.
- Tests never call a real LLM API (Groq or any other) and never need network access or API keys.
- To test code that calls the model, stub the call. Declare a small interface in the `llm` package for the one method you need (for example the `JSON` method of the client) and write a fake in the test file. If this requires changing existing constructors or types, mention it in the report.
- Do not assert on exact prompt text. Test that a prompt is built (not empty, contains the wrapped user data, contains required field names) rather than comparing whole strings.
- When you change a prompt, add or update a test that covers the changed behavior at the validator or parsing level.

### Logging

- Log the call name, `PromptVersion` and duration. Do not log user answers, stored phrases or full prompts.

## Task reports

- After finishing a task, write a report to `.agent/reports/<branch-name-with-slashes-replaced-by-dashes>.md` (create the directory if needed). Overwrite the previous report for the same branch. Do not stage or commit the report.
- The report must be self-contained and in English, so the user can forward it as is to another model. Sections:
  - Summary: what changed, 5 lines or fewer.
  - Files changed: one line per file with a short reason.
  - Decisions: what was done and what was deliberately left unchanged, with the reason.
  - Checks: each command with verbatim output and exit status.
  - Open questions and risks: anything unverified, marked as unverified.
- Never put secrets or environment values in a report (tokens, API keys, `.env` contents).
- In the chat reply give only a short summary and the report path.
