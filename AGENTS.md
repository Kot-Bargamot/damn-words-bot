# Go Code Standards

These rules are mandatory for all code in this project. If a task conflicts with a rule, say so first instead of silently breaking it.

## Working Environment

- Work only inside the project directory. Never read, create, write, copy or delete files outside it.
- Do not use `/tmp`, `/var/tmp`, the home directory or any other external location, not even for scratch files, backups or intermediate results.
- If a scratch file is truly needed, put it in `.scratch/` inside the project (it is gitignored) and delete it when done.
- Edit files directly with the edit tool, or `sed -i` on the project file. Do not build a modified copy elsewhere and copy it back.
- To see an old version of a file, use `git show HEAD:path | head -N` or `git diff`. Do not redirect output to a file.
- Do not use shell redirection (`>`, `>>`, `<`) or `$VAR`, `$(...)` and backticks in terminal commands. Use pipes (`|`) and `&&` only.
- Run commands from the project root. Do not use `cd` to leave the project.
- Do not rewrite a whole file to change a few lines. Make targeted edits. If a file looks damaged after an edit, restore it with `git checkout HEAD -- <file>` and redo the change.
- Never touch the `main` or `master` branch: do not switch to it, merge into it, commit to it or push it. Work only on the current feature branch.
- Never read or modify `.env` files, secrets, keys, or the database file.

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

## Agent Workflow

1. Before editing, read the affected packages and find existing patterns. Write in the same style.
2. Make the minimal necessary changes. Do not rewrite unrelated code.
3. Do not add new dependencies (`go get`) without my approval.
4. After changes run `gofmt -l .`, `go vet ./...` and `go build ./...`, then `go test ./...` if tests exist. Fix any problems found.
5. Keep all intermediate files, caches and output inside the project. If the Go build cache needs a location, use a directory inside the project (for example `.scratch/gocache` via `GOCACHE`), not `/tmp`.
6. Finish with a short list of changed files and the reason for each.
