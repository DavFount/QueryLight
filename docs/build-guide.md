# Querylight architecture and build guide

This is the implementation roadmap and day-to-day build guide. Read it with [architecture.md](architecture.md) for database/session/value rules and [product.md](product.md) for UX scope. The checklist below is the source of truth for completion; check an item only when its stated evidence exists.

The connection manager, explorer, SQL editor, bounded table previews, transactional row operations, table management, and CSV import are implemented across the supported engines. Saved profiles, password-free sharing, SQL recovery/history, saved queries, and basic SQL preferences are implemented. See [testing-m1.md](testing-m1.md) and the [acceptance runbook](windows-acceptance.md) for coverage and remaining native checks.

## System architecture

```mermaid
flowchart TD
    UI[Vue single-file components] --> State[Feature state and bridge adapter]
    State --> Bridge[Generated Wails bindings]
    Bridge --> App[Go application facade / typed DTOs]
    App --> Sessions[Session and operation registry]
    Sessions --> DB[Database adapter / metadata / value codec]
    DB --> SQL[database/sql and MySQL driver]
    SQL --> Servers[MariaDB or MySQL]
    App --> Preferences[Versioned local preferences: later]
    App --> Credentials[OS credential storage]
```

The frontend must never open database connections. Go converts database values to lossless bounded DTOs before returning them. The frontend polls operation state every 180 ms and retrieves completed results once. Completion events can be added later. A session ID identifies backend-owned state, not a frontend-owned connection.

### Current files and planned responsibilities

| Location | Responsibility | Current state |
| --- | --- | --- |
| `main.go` | Window configuration, dependency composition, startup/shutdown hooks | Implemented; startup/shutdown/close guard |
| `app.go` | Thin bound application facade | Implemented |
| `internal/application/` | Connections, metadata, editor registry, operations, DTOs | Implemented |
| `internal/session/` | Future extraction from application service | Deferred until needed |
| `internal/database/` | Lossless value codec and identifier quoting | Implemented; driver/metadata currently in application |
| `internal/preferences/` | Versioned metadata/preferences/history policy | Later |
| `internal/credentials/` | OS secret-store adapter | macOS Keychain and Windows Credential Manager |
| `frontend/src/features/connections/` | Future extraction from App.vue workspace | Currently in App.vue |
| `frontend/src/features/browser/` | Future extraction from App.vue workspace | Currently in App.vue |
| `frontend/src/features/editor/` | SQL state and controls | App.vue plus components/SqlEditor.vue |
| `frontend/src/features/results/` | Virtualized grid and value inspection | components/ResultsGrid.vue |
| `frontend/src/services/` | Typed Wails wrapper and error/status mapping | Implemented |
| `frontend/src/components/` | CodeMirror editor, grid, confirmation dialog | Implemented |
| `frontend/wailsjs/` | Generated Go bindings and Wails runtime | Present; never hand-edit |
| `assets/branding/` | Editable approved logo source | Present |
| `frontend/public/favicon.svg` | Browser favicon | Present |
| `build/` | App icon, platform metadata, packaging templates | Present |
| `build/bin/` | Generated desktop executable | Ignored output |

Create these packages/folders as a vertical slice needs them. Keep the facade thin and avoid a generic framework or ORM. Driver, editor, virtualization, and credential-store dependencies need validation before being adopted.

### Execution flow

1. The user explicitly connects. Go validates configuration and creates owned connection/session handles; a temporary password stays in memory.
2. Navigation requests fetch permitted schemas and tables using separate metadata connections. Table inspection quotes identifiers and binds values.
3. Run registers an operation and returns its ID promptly. Execute on the editor's dedicated connection, serializing work within that session.
4. Go scans/encodes results within row, byte, cell, and timeout limits. Return column metadata, tagged values, duration, affected rows where applicable, and explicit truncation/status.
5. The frontend accepts only results matching the active session/operation, virtualizes rendering, and retains bounded data.
6. Cancel signals the registered context. If the driver loses the connection, invalidate the session and report uncertainty about writes/transactions. Never replay SQL automatically.
7. Disconnect/shutdown cancels owned work and closes rows/connections; later transaction support must track explicit transaction state.

Bridge DTOs are defined in internal/application/types.go; generated TypeScript models are in frontend/wailsjs/go/models.ts. See [architecture.md](architecture.md) for proposed methods, tagged values, initial limits, pagination rules, and security requirements.

## Development prerequisites

Use Windows amd64 for the initial validation target. The existing environment has Wails 2.16.0, Go 1.27.2, Node 24.22.0; npm 11.19.1 and a passing Wails Doctor were reported by the user. WebView2 is required for desktop runtime. `go.mod` declares Go 1.25.0; do not change that simply to mirror the installed toolchain.

For a new machine, install compatible Go/Node tooling, the pinned Wails v2 CLI, and Windows build/runtime prerequisites, then check:

```powershell
Set-Location C:\projects\QueryLight
go version
node --version
npm --version
wails version
wails doctor
git status --short --branch
```

The scaffold already exists. Do not run `wails init` here. Local fixtures use MariaDB 11.4.12 and MySQL 8.4.11; database servers are required for integration tests, not compilation.

## Install and develop

```powershell
Set-Location C:\projects\QueryLight
npm ci --prefix frontend
go mod download
wails dev
```

`npm ci` installs from the committed lockfile. `go mod download` populates the Go module cache. Wails runs the configured Vite watcher and regenerates Go bindings while serving the desktop application. Check the generated binding diff when Go-facing methods change.

Current `wails.json` uses `npm install` for Wails' frontend installation hook and `npm run build` for production compilation; the commands above do not change that hook. Review any lockfile changes after Wails runs. Reproducible CI installation policy remains a later setup item.

Optional frontend-only work:

```powershell
npm run dev --prefix frontend
```

Browser-only Vite is useful for presentation work but cannot validate the native Go bridge. The Playwright suite supplies a deliberate test-only bridge mock. Validate actual operations through Wails.

## Validate and build

Run sequentially and stop at the first failure:

```powershell
npm run build --prefix frontend
go test ./...
go vet ./...
wails build
```

The frontend command runs `vue-tsc --noEmit` and Vite. It must precede standalone Go checks because `main.go` embeds `frontend/dist`. Go unit tests cover codecs and request validation. Tagged live integration tests cover both Docker engines; Playwright covers UI behavior with a mock. See testing-m1.md for commands and limits of that coverage.

Wails generates bindings/assets, compiles the frontend, and builds the Windows application using `wails.json`, Go code, and `build/` inputs. Output: `build/bin/querylight.exe`. This is a desktop executable, not evidence of a tested installer or signed release.

```powershell
# Manual desktop smoke test after a successful build
.\build\bin\querylight.exe
```

Check launch, title, icon, content, resize, focus, minimize/restore, and close. Compilation alone does not check these behaviors. The greeting demo has been replaced with the first database workflow.

On macOS, `wails dev` can reuse the bundle at `build/bin/querylight.app` and delete its executable when dev mode exits. For Finder testing, run `wails build`, then copy the app bundle with `ditto build/bin/querylight.app build/bin/packaged/querylight.app`. Open the copy under `build/bin/packaged/`.

## Build troubleshooting

| Symptom | Next action |
| --- | --- |
| Missing embedded `frontend/dist` | Run the frontend production build before Go checks |
| Missing frontend packages | Run `npm ci --prefix frontend`; preserve the lockfile |
| Go bindings stale | Regenerate through Wails and inspect generated changes |
| Browser UI cannot call backend | Test in `wails dev`; standalone Vite has no desktop bridge |
| Blank packaged window | Check frontend build output and asset paths, then reproduce with Wails development mode |
| WebView2/runtime failure | Run `wails doctor` and inspect the installed Windows runtime |
| Vite EPERM resolving a workspace file in an agent sandbox | Check filesystem permissions; the initial build succeeded with an approved unsandboxed retry |
| Unexpected default icon | Check both `build/appicon.png` and `build/windows/icon.ico`; Explorer may cache icons |

Never resolve build trouble by disabling TLS, logging secrets, deleting lockfiles blindly, or testing destructive SQL on a user's database.

## Delivery checklist

Checked items have existing evidence from setup or explicit product approval. Unchecked items remain work, including manual validation. Update this checklist in the same change that completes an item.

### Foundation

- [x] Inspect the existing Wails Vue/TypeScript scaffold.
- [x] Confirm Wails 2.16.0, Go 1.27.2, and Node 24.22.0 locally.
- [x] Record user-reported npm/WebView2/Wails Doctor status.
- [x] Establish Wails v2, Go, Vue 3, TypeScript, and Vite as the settled stack.
- [x] Initialize local Git on `main`.
- [x] Observe and document the configured GitHub origin.
- [x] Add ignore rules for build output, dependencies, and common secret/database files.
- [x] Document product scope, UX principles, architecture, decisions, and milestones.
- [x] Add AGENTS.md contributor instructions.
- [x] Add this build guide and tracked completion checklist.
- [x] Fix the scaffold App.vue script parsing issue.
- [x] Set the window and HTML display title to Querylight.
- [x] Create logo source, favicon, PNG app icon, and multi-size Windows ICO.
- [x] Receive user approval of the logo; preserve this design as the baseline.
- [x] Pass frontend typecheck and production bundle during initial setup.
- [x] Pass Go compilation/test command (no test files yet) and go vet during initial setup.
- [x] Build `build/bin/querylight.exe` successfully during initial setup.
- [ ] Manually smoke-test the packaged executable and `wails dev` UI.
- [ ] Inspect favicon and Windows icon at small sizes/in Explorer.
- [ ] Confirm remote ownership, visibility, authentication, and hosted repository spelling.
- [ ] Decide licensing and research name availability before public distribution.
- [x] Initial commits exist; first workflow committed as 7cb131c. Subsequent fixes require a separate user-authorized commit.
- [ ] Push only after remote details and push authorization are confirmed.

### M1A — compatibility and contracts

- [x] Add local Compose services and synthetic initialization fixtures; see [database testing](database-testing.md).

- [x] Select and verify initial fixture versions: MariaDB 11.4.12 and MySQL 8.4.11.
- [x] Start both local containers healthy and smoke-test fixture counts, numeric boundaries, binary, oversized cells, and zero dates (2026-10-15).
- [x] Create disposable test databases and a documented fixture runner.
- [x] Validate the MySQL driver on both local engines without TLS.
- [ ] Validate trusted-certificate TLS, rejection paths, and custom certificate requirements.
- [x] Define bridge DTOs, safe error codes, operation states, and ownership rules.
- [x] Implement/test lossless cell conversion including NULL, BIGINT, DECIMAL, temporal, JSON, BIT, binary, and invalid text bytes.
- [x] Verify dedicated session variables, isolation, cancellation-induced connection loss, and honest uncertainty feedback.
- [ ] Exercise independent network/server loss and uncertain commit acknowledgement with a controlled fault fixture.
- [ ] Finalize row/byte/cell/time/concurrency limits using measurements.

### M1B — connection and browsing

- [x] Implement temporary connection form and backend config validation.
- [x] Implement session registry, explicit disconnect/reconnect, and shutdown cleanup.
- [ ] Cover bad credentials, network failure, TLS failure, and timeout feedback.
- [x] Implement permitted schema/table listing and refresh.
- [x] Implement bounded table inspection with safe identifier quoting/value binding.
- [x] Order first-page previews by primary key where present; label missing-primary-key ordering.
- [x] Verify server-side preview filters, native sorting, and deterministic keyed pagination across PostgreSQL 17.12, MariaDB 11.4.12, and MySQL 8.4.11. Fixture and browser checks verify rows beyond the first page and adjacent page boundaries.
- [x] Verify filtering, sorting, and keyed pagination in the packaged macOS app (user-confirmed, 2026-11-29). [Cross-engine browsing smoke test](testing-m1.md#cross-engine-table-browsing)
- [x] Show loading, empty, failed, disconnected, and truncated states.

### M1C — editor and results

- [x] Validate/adopt CodeMirror 6 with keyboard/focus behavior.
- [x] Implement explicit single-statement run, operation registration, and cancellation.
- [x] Display results/affected rows, elapsed time, errors, and connection context.
- [ ] Handle unexpected result sets explicitly with multiStatements disabled.
- [x] Validate/adopt a grid virtualization solution; bound retained data.
- [x] Support duplicate column names, NULL styling, complete-value copying, and oversized-cell indicators.
- [x] Prevent late results from replacing newer session/run state.

### M1 acceptance gate

- [ ] Pass the value/metadata fixture matrix on both recorded engine versions.
- [x] Demonstrate row and serialized-byte caps and explicit truncation.
- [ ] Demonstrate responsive editor/grid behavior while a slow query runs.
- [ ] Verify cancel, disconnect during work, repeated execution, and cleanup.
- [ ] Verify SQL errors preserve editor contents and writes report affected rows.
- [x] Verify cancellation never claims rollback or definite non-execution.
- [ ] Record performance measurements and known limitations on Windows.
- [x] Pass frontend/Go checks, six browser UI tests, live integration on both engines, and the Windows package build for this implementation.
- [ ] Manually validate the real desktop workflow: connect → browse → inspect → execute.

### M2 — persistence

- [x] Save versioned connection metadata and implement macOS Keychain and Windows Credential Manager password adapters.
- [x] Import and export a password-free connection file. Verify credential exclusion, missing or inaccessible credentials, and deletion in tests.
- [x] Round-trip a disposable credential in the macOS Keychain.
- [x] Verify save with password, export, delete, import, and reconnect after restarting `wails dev` on macOS (user-confirmed, 2026-11-27).
- [x] Confirm the separate packaged macOS test copy opens from Finder (user-confirmed, 2026-11-27).
- [ ] Verify saved connection and import/export flows in both packaged desktop apps, including Windows Credential Manager runtime.
- [x] Add versioned preferences for default SQL mode and keyed PostgreSQL page size. Tests verify defaults, restart persistence at the storage boundary, and preservation of files with unsupported versions.
- [x] Add connection-scoped query history with a first-use disclosure, opt-out, retention limits, and clear. Go, browser, and both database fixture suites pass.
- [x] Verify history records a submitted query and excludes a later query after opting out in the packaged macOS app (MySQL fixture, user screenshot, 2026-11-27).
- [x] Verify the History dialog and relocated SQL recovery setting on Windows, including history opt-out and restoring unsent SQL after restart without execution (user-confirmed, 2026-11-30). Explicit native History clear remains a separate subcase.
- [x] Add named saved queries with connection context, rename and delete, and explicit execution. Go storage tests, the PostgreSQL fixture, and browser checks pass.
- [x] Verify native macOS save, Open SQL, explicit execution, connection isolation, and persistence after restart (user-confirmed, 2026-11-27).
- [x] Add tab/disconnect/native-close guards for in-memory SQL and running work.
- [x] Add opt-in recovery for unsaved SQL. Go tests cover bounded checkpoints and deletion. Browser tests cover opt-in, restart, restore without execution, and discard.
- [x] Verify the packaged macOS app lists a recovered draft after restart and restores it without execution after reconnecting to the MySQL fixture (user screenshots, 2026-11-27).
- [x] Verify that turning recovery off clears saved copies across a native macOS restart (user-confirmed, 2026-11-27).
- [x] Replace native Yes/No close confirmation with a styled in-app dialog and Go-owned confirmation handshake; model/browser checks cover cancellation, safe focus, repeated requests, stale tokens, and errors. Native Windows safe focus, Escape, blocked Apply shortcut, draft/CSV retention and confirmed exit passed (user-confirmed, 2026-11-30).
- [ ] Verify no passwords or default SQL logging in settings/logs/history.

### PostgreSQL foundation

- [x] Add a PostgreSQL 17.12 service to the disposable Compose fixtures, with a restricted application role and a separate data volume.
- [x] Verify saved-profile connection, schema permissions, bounded read-only previews, exact values, dedicated sessions, one-statement execution, and cancellation on PostgreSQL 17.12. MariaDB 11.4.12 and MySQL 8.4.11 regressions pass.
- [x] Verify TLS configuration uses hostname validation with no plaintext fallback. Verify a TLS-required connection fails against the plaintext-only fixture.
- [x] Pass the 17 browser checks, macOS build, and Windows cross-compilation for the integration.
- [x] Verify a native macOS connection to the PostgreSQL fixture and execute a query that returns the expected database and schema (user screenshot, 2026-11-27).
- [x] Verify native macOS SQL editor schema switching and cancellation feedback, including the action to open a new SQL session (user screenshots, 2026-11-27).
- [x] Verify the native macOS app opens a PostgreSQL table with a quoted identifier and displays an ordered read-only preview (user screenshot, 2026-11-27).
- [x] Verify a certificate/hostname-verified PostgreSQL connection using the production ops-dashboard endpoint as a test-only probe, followed by user-confirmed native connection with verified TLS enabled (2026-11-30). No production writes. The local PostgreSQL fixture still uses plaintext; disposable protocol tests separately cover trusted/invalid certificates and TLS refusal.
- [x] Apply PostgreSQL table filters and native sorting before the preview limit. PostgreSQL 17.12 fixtures and browser checks cover rows beyond the default preview, NULL versus empty text, and sort direction.
- [x] Verify PostgreSQL filters and sorting in the native macOS app, including exact empty text versus a nonmatching word (user-confirmed, 2026-11-27).
- [x] Add transactional PostgreSQL text/NULL updates for eligible keyed tables. Live fixture tests cover column privileges, filtered previews, conflicts, deferred constraints, schema drift, and uncertain commit. All 20 browser tests and the macOS build pass.
- [x] Verify [native PostgreSQL updates](testing-m1.md#postgresql-transactional-updates) in the packaged macOS app, including review, apply, NULL versus empty text, and draft retention after a conflict (user-confirmed, 2026-11-28).
- [x] Add PostgreSQL row insertion through queued drafts, with explicit server-default, NULL, and empty-string handling. Live fixture tests verify generated IDs and stored values.
- [x] Add PostgreSQL schema and table creation in the explorer, with generated DDL review. Live fixtures verify table creation and schema permission feedback.
- [x] Add supported PostgreSQL typed edits, row deletion with original-value checks, and transaction controls on dedicated SQL tabs. Live fixture tests verify conflicts, commit, rollback, and failed-transaction state.
- [x] Verify schema and table creation, SQL review, Add row, row deletion, editor commit and rollback, SQL error handling, and pagination in the packaged macOS app (user-confirmed, 2026-11-28).
- [x] Verify that SQL mode and PostgreSQL preview page size persist through a native Windows app restart (user-confirmed, 2026-11-30). [Native workflow checks](testing-m1.md#postgresql-creation-row-drafts-transactions-and-pagination)
- [x] Verify table rename for PostgreSQL 17.12, MariaDB 11.4.12, and MySQL 8.4.11 using live fixtures and quoted identifiers. Browser tests cover DDL review, saved query editing, and explorer refresh.
- [x] Verify table rename and the matching saved-query review prompt in the packaged macOS app (user-confirmed, 2026-11-29). [Native test steps](testing-m1.md#cross-engine-table-rename-and-saved-sql-review)
- [x] Verify table deletion, exact-name confirmation, and foreign-key failure against the three disposable fixtures.
- [x] Verify native table deletion and saved-query review (user-confirmed, 2026-11-29).
- [x] Verify guided table creation, generated IDs, and literal defaults on PostgreSQL 17.12, MariaDB 11.4.12, and MySQL 8.4.11.
- [x] Verify native table creation (user-confirmed, 2026-11-29).
- [x] Verify transactional row insertion, typed edits, and conflict-checked deletion on all three live fixtures.
- [x] Verify native cross-engine row editing, including Add row, server defaults, NULL, empty text, and queued row deletion (user-confirmed, 2026-11-29). [Native test steps](testing-m1.md#cross-engine-row-editing)
- [x] Add a Structure view across PostgreSQL, MariaDB, and MySQL with column, index, key, and constraint metadata and reviewed contextual changes.
- [x] Verify the Structure view, type dropdown, and foreign-key creation after correcting incompatible column types (user-confirmed on macOS, 2026-11-29). [Native Structure checks](testing-m1.md#table-structure)
- [ ] Support all server-valid column types in each engine’s creation and editing forms.
- [x] Add reviewed object grants/revokes, login/group-role creation, and membership workflows on PostgreSQL, MariaDB, and MySQL. Live role-based sign-in, default activation and revocation tests pass on all three fixtures; direct grants and PostgreSQL ownership are distinguished in the UI.
- [x] Verify the revamped permission workflow and role-based sign-in across PostgreSQL, MariaDB, and MySQL in the native Windows app (user-confirmed, 2026-11-30). [Exact walkthrough](testing-m1.md#permissions-and-role-membership)
- [ ] Verify the revised permission workflow in the native macOS app.

### Windows desktop acceptance — user report, 2026-11-30

- [x] PostgreSQL CSV rollback on a line-3 duplicate name, followed by successful corrected import (user-confirmed with screenshots).
- [x] PostgreSQL posts body Apply Changes and Ctrl+S, checked through an independent SQL tab (user-confirmed).
- [x] SQL recovery, settings restart, styled close, history opt-out, saved-query restart/isolation, saved password reconnect and password-free profile sharing (user-confirmed exact seven-test sequence). Full platform/engine edge cases remain separate.
- [x] MariaDB and MySQL rollback, explicit commit, and implicit DDL commit feedback with independently visible inserted rows (user-confirmed).
- [x] PostgreSQL exact clipboard values and slow-query Cancel/Disconnect/reconnect without replay (user-confirmed).

- [x] PostgreSQL queued post edit detects a competing SQL update, retains the draft, and supports discard/refresh (user-confirmed).
- [x] PostgreSQL rollback removes an uncommitted insert; a separate editor cannot see it before commit (user-confirmed).
- [x] PostgreSQL confirmed commit makes the insert visible in a separate editor (user-confirmed).
- [x] PostgreSQL division-by-zero marks the open transaction failed, disables Commit, and recovers after Rollback (user-confirmed).

- [x] Expand automated acceptance coverage: real three-engine disconnect/shutdown rollback, repeated CSV rollback/import, settings reload, per-engine transaction error controls, CSV failure/unknown outcomes, clipboard failure, and disconnect without replay. All 43 Edge/model checks and the local live suite passed (2026-11-30). Exact native cases remain in the [runbook](windows-acceptance.md).
- [x] Verify Windows Credential Manager create/read/replace/delete through a fresh synthetic entry, with automatic cleanup (opt-in nativeacceptance test, 2026-11-30). This does not substitute for the full GUI/profile restart workflow.

- [x] Saved Connections.
- [x] Creating Tables.
- [x] Creating Index and Keys.
- [x] Structure View.
- [x] Renaming Tables + Saved Query Review.
- [x] Permissions.
- [x] Creating Accounts.

These passes record the original named workflows and subsequent exact PostgreSQL/MariaDB/MySQL tests. The original seven labels had no engine breakdown; later test scopes are recorded explicitly above. Advanced typed/NULL/insert/delete combinations, other-engine table conflicts/CSV rollback, explicit native history clear, and independent network-loss/unknown-commit cases remain separate. See [Windows acceptance report](testing-m1.md#windows-acceptance-report--2026-11-30).

### M3 and distribution

- [x] Implement reviewed database creation across PostgreSQL, MariaDB, and MySQL with exact-name confirmation, dedicated non-editor execution, permission/duplicate feedback, unknown-outcome inspection, and explicit PostgreSQL connection setup. Go unit/live tests pass on the three fixture engines (2026-11-30).
- [x] Verify native Windows database creation on all three engines and the revised dialog UX (user-confirmed, 2026-11-30). [Manual steps](testing-m1.md#database-creation)
- [ ] Verify database creation on macOS and separately record native cancellation/uncertain-outcome inspection.
- [ ] Add advanced database options and reviewed database configuration/deletion under separately agreed scope.

- [x] Add bounded table identity/column metadata and structural candidate reasons; unit rules and keyed/keyless metadata checks passed on both fixture engines (2026-10-15). This does not enable editing or validate write privileges.
- [x] Define the connection/explorer/editor UX and queued editing design in [ui-design.md](ui-design.md).
- [x] Implement bounded local text/NULL drafts, change indicators, pending row counts, review/discard, and navigation guards. Model/browser regressions pass; native draft acceptance pending.
- [x] Implement Ctrl+S/Cmd+S and Apply Changes with Go-owned text/NULL transactions.
- [x] Verify text/NULL apply, rollback after a partial constraint failure, concurrent edits, exact value checks, and schema drift on MariaDB 11.4.12 and MySQL 8.4.11.
- [x] Verify that a simulated lost commit acknowledgement after a real commit reports uncertainty and blocks replay on both fixture engines.
- [x] Smoke-test native Apply Changes on macOS against the local MariaDB fixture (user-confirmed, 2026-11-27).
- [x] Verify the native macOS app reports a conflict and retains the draft in Review Changes after a competing MariaDB update (user screenshots, 2026-11-27).
- [x] Verify native Windows PostgreSQL text Apply Changes/Ctrl+S with independent SQL verification (user-confirmed, 2026-11-30).
- [ ] Verify remaining native Windows typed/NULL/insert/delete table-apply combinations and MariaDB/MySQL table-update conflicts.

- [x] Implement explicit transactions on dedicated editor connections across all three engines. Live fixtures verify commit, rollback, and implicit DDL commit feedback.
- [x] Verify the permissions checklist, account host detection, and sign-in with a newly created account in the packaged macOS app (user-confirmed, 2026-11-29).
- [ ] Record native transaction and table-editor acceptance by engine. [Cross-engine management checks](testing-m1.md#cross-engine-management)
- [ ] Validate implicit DDL commits and transaction/connection-loss recovery.
- [ ] Add table editing only with reliable row identity and conflict feedback.
- [ ] Configure CI to reproduce install, checks, and Windows builds.
- [ ] Decide versioning, metadata, installer, signing, and release update policy.
- [ ] Validate artifacts on a separate Windows environment with WebView2.
- [ ] Complete license/name/release review before publishing.
- [x] Verify bounded CSV parsing, column mapping, stored defaults and NULL, and line-specific transactional rollback on all three live database fixtures.
- [x] Verify native MariaDB CSV import on macOS, including generated IDs, a quoted comma, and a blank field mapped to NULL (user-confirmed, 2026-11-29).
- [x] Verify native Windows PostgreSQL CSV import into mock users/posts, rollback on a duplicate unique name, and corrected repeat import (user-confirmed with screenshots, 2026-11-30).
- [ ] Verify native CSV rollback and repeat import on MariaDB/MySQL. [CSV smoke test](testing-m1.md#csv-import-into-an-existing-table)
- [ ] Implement the [full database manager milestones](milestones.md#full-database-client-and-manager) for object management, SQL workflows, data transfer, backup and restore, and operational tools.
- [ ] Add SSH tunneling and verify it with the [isolated Compose gateway fixture](milestones.md#later-ssh-fixture).
- [ ] Reassess tray behavior only through separately agreed scope.

No tray behavior is implemented or required by this roadmap. The approved app mark can be adapted if an intentional background feature later needs a tray icon.
