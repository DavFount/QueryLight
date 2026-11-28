# Architecture

Implemented first slice: the application service owns connections, dedicated editor sessions, metadata, and cancellable operations; the database package handles lossless value conversion and identifier quoting. Vue uses a connection/explorer/tab workspace, lazy-loaded CodeMirror 6, and TanStack row/column virtualization. Split session/metadata packages as complexity grows rather than introducing empty layers. The current facade uses GetOperation polling every 180 ms instead of completion events; completed immutable results are retrieved once by the UI.

Execution mode is explicit: Rows uses QueryContext; Statement uses ExecContext for affected-row counts. Both can modify data. No SQL is automatically replayed to infer a mode. SQL tabs are connection-bound; changing the explorer schema affects new tabs only. Closed editor connections are physically discarded to prevent session/transaction state leaking into pooled metadata work.

See [build-guide.md](build-guide.md) for the system diagram, file responsibilities, execution flow, build procedure, and implementation checklist. This document defines the database and boundary constraints in more detail.

Go owns transport, credentials, sessions, execution, cancellation, and value conversion. Vue owns presentation and editor/navigation state. Wails exposes a small typed facade with generated bindings; driver objects and DSNs never cross it.

Introduce packages as needed: `internal/application` for use cases/DTOs, `internal/database` for driver/metadata/codecs, `internal/session` for lifecycle/cancellation, `internal/credentials` for OS-backed passwords, and later `internal/preferences` for general preferences. In `frontend/src`, use `components`, feature folders for connections/browser/editor/results, and a typed bridge service. Prefer Vue script/template/style single-file components. Do not create empty abstractions ahead of features.

Proposed driver: database/sql + go-sql-driver/mysql, validated on both engines before adoption. No ORM. Build configuration through the driver's config API. Set connection/read/write timeouts; verify TLS and never silently downgrade it. Temporary passwords stay in memory. Saved passwords live in macOS Keychain or Windows Credential Manager. A versioned local profile file contains connection metadata, opaque IDs, and a password reference flag. Go binds each vault lookup to the profile ID, host, port, username, and TLS setting. Missing or inaccessible vault items leave the profile usable with a temporary password. A separate versioned import/export format permits only connection settings and assigns a fresh local ID on import. SQL history is sensitive, opt-in, and needs retention/deletion controls.

## SQL recovery

Recovery is disabled by default. Opt-in stores only edited SQL tab text, its server address, schema, run mode, and an opaque tab ID in a versioned, user-local file. The file contains plain SQL text. Go bounds each tab to 128 KiB and the inventory to 32 tabs and 1 MiB of SQL. Each successful checkpoint replaces the tab’s previous copy. Explicit tab close discards it. Disconnect flushes edited tabs before closing the workspace, and restart recovers the last successful checkpoint. Turning recovery off clears saved copies and invalidates queued writes from the previous opt-in. Restoration requires a matching connected server and available schema, and opens a fresh editor session without executing SQL.

## Session lifecycle

A server profile is distinct from an editor session. Each editor owns a dedicated sql.Conn, serializing execution to preserve session variables and future transaction state. Metadata/table inspection uses separate connections. Bound sessions and concurrency. Future transactions belong to that same editor connection, with explicit begin/commit/rollback state; DDL can implicitly commit.

Proposed facade: Connect, Disconnect, ListSchemas, ListTables, InspectTable, StartExecution, GetExecutionResult, CancelExecution. Register an opaque operation ID before starting work; return it promptly. Events carry IDs/status, with result retrieval available after a missed event. Validate handle ownership and invalidate stale responses. Use contexts and close rows/connections/cancel functions on all paths and shutdown.

Cancellation can close the driver connection. Mark lost sessions unusable, report uncertain write/transaction outcomes honestly, and require explicit reconnect. Never retry user SQL automatically. Timeout/cancel is not proof a write did not happen. Errors use stable codes and safe messages without credentials, DSNs, or raw SQL in diagnostics.

## Lossless boundary

Table inspections additionally return optional TableMetadata with engine, primary-key membership, and up to 256 columns describing data type, nullability, and generated status. Arbitrary SQL results do not carry table eligibility. Structural candidacy currently requires an InnoDB base table and primary key; with column and key support checked per draft. Apply independently revalidates the table definition and original row state. The server enforces privileges when statements execute. The final serialized inspection result is checked against the 5 MiB cap after metadata is attached.

Local text drafts live in each Vue table tab, separate from the immutable fetched result. Each draft retains original tagged value and complete original primary-key identity; row/column positions locate the cell only within that fixed preview and must never become SQL predicates. Refresh is guarded rather than reattaching drafts to new row positions. The pure draft model enforces text/NULL eligibility, coalescing, UTF-8 validity, 256 KiB per cell, 256 changed cells and 1 MiB serialized drafts per tab. Review and Discard operate on the active tab. Apply sends changed values and positions against an opaque inspection ID. Go resolves positions against its bounded immutable preview and derives all SQL identifiers, original key values and edited-cell comparisons from that snapshot. Supported key cells are complete integer, text or binary values. Native close conservatively prompts whenever any connection remains open, including table-only workspaces; its message includes local drafts. Unqueued inspector input is temporary until Queue draft.

Apply uses a separate Go-owned InnoDB transaction, with a metadata lock across schema checks and writing. It locks and checks the original keys and edited cells before writing, compares exact NULL/byte payloads independent of collation, and verifies the stored values before committing. Failed batches retain drafts. A failed commit acknowledgement consumes the preview’s apply capability and requires reconciliation. The client never replays apply automatically. Trigger effects on nontransactional tables or other external systems are outside the rollback guarantee.

The Wails 2.16.0 Windows QuestionDialog returns canonical Yes/No strings and ignores custom captions. Close confirmation uses Yes to exit and No as default/cancel to keep working; any error or unrecognized response keeps the window open. Regression tests cover the response mapping and option defaults; native confirmation still requires desktop acceptance.

Use tagged cell DTOs: null, integer, decimal, float, text, temporal, json, binary, unsupported. Non-null payloads are strings; binary uses base64. Retain original column metadata and integer signedness. Use positional column IDs so duplicate column names work. Never convert BIGINT or DECIMAL to JavaScript Number. Keep temporal server text including zero dates/fractional seconds and raw JSON text; keep original payload separately from formatted display. Unknown types retain bytes and metadata instead of guessing.

Validate scanning with parseTime=false: parseTime=true converts dates into time.Time, including zero-date normalization. Test BIT, unsigned BIGINT, decimal scale, invalid UTF-8, timezone/session behavior, JSON differences, and binary against both engines. Clipped/unavailable values must be explicitly marked and cannot be copied as complete originals.

## Bounds

Proposed defaults requiring fixture validation: 500 rows, 5 MiB serialized result, 256 KiB per cell, 30-second execution timeout. Enforce in Go before the bridge, including base64/JSON overhead. Bound retained frontend data as well as virtualizing the DOM.

Do not append LIMIT to arbitrary SQL. Stop scanning at caps, close rows promptly, and report truncation; this does not bound server work. Keep multiStatements disabled and explicitly reject/handle unexpected extra result sets. Stored procedure/multiple-result support is deferred.

For table inspection, quote discovered identifiers with escaped backticks and bind user values. Prefer keyset pagination with primary/unique-key ordering. Without a suitable key, offer bounded inspection with an unstable-order warning; concurrent writes can change pages.

References: [driver documentation](https://github.com/go-sql-driver/mysql) covers cancellation and parseTime; [Wails v2 layout](https://v2.wails.io/docs/gettingstarted/firstproject/) describes build inputs.
