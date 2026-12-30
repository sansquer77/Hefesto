# AGENTS.md

Guidance for AI coding agents working in this repository. Read it before changing code.

## Project

**Hefesto** is a Go monolith with an embedded Next.js frontend, backed by PostgreSQL. It runs an LLM multi-agent system for authorized penetration testing and security audits: planner, worker, main-agent, and reporter roles coordinate through an exploration graph, record findings with traffic evidence, and produce reports.

- Product name: **Hefesto**.
- Technical identifiers keep the `artex` name: Go module `github.com/Autumn-27/artex`, binary `artex` (`cmd/artex`), environment variables `ARTEX_*`, and the upstream attribution. Do not rename them without an explicit request.
- Upstream: ARTEX by Autumn-27. License AGPL-3.0; a network-deployed derivative must make its source available.

## Layout

| Path | Contents |
| --- | --- |
| `cmd/artex/` | Entry point (`main.go`): flags `-addr` (default `:8787`), `-proxy` (`127.0.0.1:8788`), data dir. |
| `server/` | HTTP API (`/api/*`), routes, settings, scheduler, notifier, embedded UI (`webui/`). Tests here are the largest group. |
| `agent/` | Agent runtime: tool sets (`tools*.go`), tool catalog and bindings (`toolcatalog.go`), prompts, finding workflow, provider adapters. |
| `db/` | PostgreSQL access. `db/schema.sql` is embedded and applied on every start. |
| `intercept/`, `traffic/`, `evidence/` | Traffic capture, intercept rules, evidence blobs. |
| `report/` | Markdown and CSV report generation. |
| `notify/` | Notification channels. Email (SMTP) only. |
| `config/` | Config loading (`config.json`, env). |
| `llmpool/`, `llmrec/`, `sidequestion/`, `mcphttp/`, `guard/`, `enrich/` | LLM pool and recording, side questions, MCP over HTTP, safety hooks, enrichment. |
| `web/` | Next.js frontend (App Router, shadcn/ui, Tailwind, Biome). |
| `skills/` | Skill definitions mounted into the container at `/app/skills`. |
| `design.md` | Visual identity rules. Required reading before any UI change. |
| `docs/` | Project documentation. |
| `docs 2/`, `scripts 2/` | **Ignore.** Do not read, analyze, modify, or use them in any analysis or update. |

## Commands

Go (module requires Go 1.26):

```sh
GOPROXY=off go build ./...
gofmt -l $(git ls-files '*.go')          # must print nothing
go vet ./<pkg>
go test ./<pkg> -count=1 -run <Name> -v   # targeted
```

Full suite (CI runs a subset with `-race -p 1`):

```sh
go test ./... -count=1 -p 1
```

Database-backed tests need PostgreSQL and read the DSN from `ARTEX_PG_DSN`, for example `postgres://user:pass@127.0.0.1:5432/artex?sslmode=disable`. Without it they skip. `agent` and some other packages suffix the database name (`artex_agent`, etc.) through `db.SuffixTestDatabase`.

- Run DB tests only against a **local** PostgreSQL that you control.
- Tests that share tables must clean up what they create, including after `t.Fatal`. Register the close of the DB handle with `t.Cleanup` before row-deleting cleanups, because cleanups run in LIFO order. See `db/config_max_tokens_test.go`.
- Fixed literals (IPs, profile names) collide across runs. Use unique values or clear them before and after the test.

Frontend (`web/`, npm scripts):

```sh
cd web && npm ci
npm run check        # biome check
npm run build:static # static export embedded into the binary
npm run dev          # next dev, /api proxied to :8787
```

Whole-stack dev: `./dev.sh` (backend :8787, proxy :8788, frontend :5173).
Single binary: `./build.sh` (honours `ARTEX_*` variables; see the header of `build.sh`).
Container: `docker compose up -d --build`, configured from `.env` (template: `.env.example`).

## Code readability and good practices

Code is read far more often than it is written. Optimise for the next reader, who may be in a hurry and may not know the feature.

### Readability (all languages)

- **Names say what a thing is or does.** Prefer `findingRowKey` to `key2`, `retryAttempts` to `n`. Use the domain vocabulary already in the code (finding, intent, task, exploration node) rather than inventing synonyms.
- **Short functions with one job.** If a function needs a comment to explain its sections, split it at those sections. Extract a helper when the same block appears twice.
- **Guard clauses and early returns** instead of deep nesting. The happy path should read straight down the function.
- **No dead code.** Delete unused functions, parameters, fields, flags, and commented-out blocks. Version control keeps the history. Do not leave `_ = x` placeholders to silence the compiler; remove the variable.
- **No magic values.** Name constants (limits, timeouts, status strings, sizes) with a `const` block, as `db/cwe.go` and `server/cwe.go` do.
- **One concept per file where practical.** Match the file-naming pattern of its package (`finding_*.go`, `cwe.go`, `*_test.go`).
- **Comments explain why, not what.** Document invariants, non-obvious ordering, concurrency guarantees, and external constraints (for example, why a lock or transaction is needed). Do not restate the code. Do not add comments that will go stale with the next edit.
- **Keep diffs readable.** Do not reformat or reorder unrelated code in the same change.

### Go

- Format with `gofmt`. Keep the existing style of the surrounding file.
- **Errors:** return them with context (`fmt.Errorf("load finding %d: %w", id, err)`). Use `%w` so callers can `errors.Is`. Define sentinel errors (`ErrUnknownCWE` in `db/cwe.go` is the model) when callers must branch on them.
- **Do not log-and-continue** on paths that affect data. Log only at the boundary that decides what the user sees.
- **Context:** accept `context.Context` as the first parameter for anything that does I/O or may block, and pass the caller's context down. Do not start `context.Background()` inside a request path.
- **Concurrency:** protect shared state with a named mutex defined next to the data it guards. Keep critical sections short. Do not hold a lock across network or database calls unless the design requires it, and say so in a comment.
- **Transactions:** a multi-step write belongs in one transaction, through a `...Tx(tx *sql.Tx, ...)` helper that the public method wraps. See `db/finding_patch.go`.
- **Interfaces:** define them where they are consumed, and keep them small.
- **Zero values:** make them useful. Avoid pointer fields when a zero value means "not set" is clear; use pointers when "not set" must differ from "set to zero", as the PATCH bodies do.
- **Database access goes through `db` methods.** Do not put SQL in `server` handlers.
- **Input at the edge:** handlers validate and normalise input (trim, parse, range-check) before calling `db`. Reject bad input with 400 and a message that names the field.

### Testing

- Test names describe the behaviour: `TestPatchFindingIsAtomicPG`, not `TestPatch2`.
- Prefer table-driven tests for pure logic, with the case name in the table.
- Assert the outcome that matters, and include the actual value in the failure message.
- DB-backed tests get the `PG` suffix when they need PostgreSQL, and skip cleanly when `ARTEX_PG_DSN` is unset.
- A regression test comes with the fix. Do not delete or weaken a test to make it pass; find out why it fails.

### Frontend (TypeScript / React)

- No `any`. Model API responses with the types in `web/src/lib/types.ts`, and add new fields there when the backend adds them.
- Keep components focused. Move data loading and mutations out of presentational components into hooks or the page-level container, as the existing pages do.
- Handle loading, empty, and error states explicitly. Show the error to the user with the toast helper already in use; do not swallow it.
- Use `Biome` (`npm run check`) as the style authority. Do not add a second formatter or linter.
- Prefer existing components (`web/src/components/ui/*`) over new ones. Do not duplicate a component that already exists under another name.

## Conventions

### Database

- `db/schema.sql` runs idempotently on each start. New columns use `ADD COLUMN IF NOT EXISTS` with a default; new tables use `CREATE TABLE IF NOT EXISTS`.
- Built-in tool seeds are first-insert only. Upgrades to existing installs go through explicit, idempotent helpers that do not overwrite user edits or bindings.
- `text[]` columns: read with `array_to_json(col)::text` and `json.Unmarshal`; write with `$n::text[]` and `marshalStringArray`. pgx stdlib cannot scan arrays directly into `[]string`.
- Archive restore uses `json_populate_recordset`, which inserts `NULL` for absent keys. Rows from older archives must be normalised first (see `normalizeArchivedFindingVersions`).

### Agent tools

- Every domain tool must survive nil stores: `TestDomainToolsSurviveNilStores` calls each tool with `{}` and populated input and expects no panic and no transport error.
- Tools that do not touch a target go in `intercept/target_extract.go` `noTargetTools`.
- Validate agent-supplied values against local state. Do not trust model memory for identifiers. Drop low-confidence or invalid proposals with a warning rather than failing the whole action, when the action has value without them.

### Frontend

- Use the semantic tokens in `web/src/app/globals.css` and the existing components (`web/src/components/ui/*`). Do not add colours, fonts, or shapes outside `design.md`.
- A change to the default theme, logo, or default font must update `design.md` in the same change.
- Use `StatusBadge` and `toneClasses` for status tones.
- Labels in the UI are English. Keep `API`/`Hefesto` branding consistent.

### Findings and reports

- Findings are stored in `findings` and mirrored into the exploration node payload. Any change to a finding field must update both sides, in one transaction (see `db/finding_patch.go`).
- Report/export code (`report/`) and the UI both read the same fields. A field added to the API must reach the exports and the detail view, or the omission must be deliberate.

### Notifications

- Email (SMTP) is the only supported channel. Legacy channels may remain in the code but must not be dispatched, edited, or tested.

## Safety rules for agents working here

- Development, tests, and documentation are local work. Do not start the platform against real assets, real targets, or real third-party services.
- Before running a test, make sure it cannot reach real services or modify a shared database. Use local PostgreSQL and local fixtures. If isolation cannot be guaranteed, stop that step and continue with local-only work.
- Do not put secrets in the repository, in commits, in logs, or in test fixtures. `.env`, `config.json`, `data/`, and `keys/` are git-ignored; keep them that way.
- Credentials are encrypted at rest (`db/secrets.go`, AES-256-GCM, AAD `<table>.<column>`). Sealed columns: `llm_profiles.api_key`/`proxy`, `task_credentials.password`, `mcp_servers.env`, `notification_channels.config`, `tools.exec` (custom tools with `system=false`), `traffic_evidence_snapshots.req_head`/`resp_head`, and the secret keys in `settings`. Encrypt on write and decrypt on read in the `db` layer only; never add a plaintext fallback on decryption failure, and do not print or log these values.
- The key is `ARTEX_SECRET_KEY` (or `keys/secret.key`). Never commit it, never put it in test output, and keep it out of logs (`server/env_scrub.go` removes it from child processes).
- Do not make network calls to external services from tests. The CWE updater (`server/cwe.go`) fetches from `cwe.mitre.org` only when enabled; tests must not trigger it.
- Operating the platform against real targets requires written authorization from the system owner, and the scope of that authorization must be recorded outside the code. This file does not define that process.

## Git and change hygiene

- Do not commit or push unless the user asks. Leave unrelated working-tree changes alone; do not revert or reformat other people's work.
- Do not delete or restore files you did not create without checking with the user first.
- Report what changed, which files, which checks ran, and what could not be verified.
- Keep changes scoped to the request. Do not refactor adjacent code as a side effect.

## Verification checklist before reporting done

1. `GOPROXY=off go build ./...` passes.
2. `gofmt -l` on changed Go files prints nothing.
3. Targeted tests for the change pass; DB-backed tests were run against a local PostgreSQL when they apply.
4. For frontend changes: `npm run check` passes, and the change follows `design.md`. If `web/node_modules` is absent, say so instead of claiming a build passed.
5. `git diff --check` is clean.
