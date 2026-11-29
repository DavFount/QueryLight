# Architecture

Implemented first slice: the application service owns connections, dedicated editor sessions, metadata, and cancellable operations; the database package handles lossless value conversion and identifier quoting. Vue uses a connection/explorer/tab workspace, lazy-loaded CodeMirror 6, and TanStack row/column virtualization. Split session/metadata packages as complexity grows rather than introducing empty layers. The current facade uses GetOperation polling every 180 ms instead of completion events; completed immutable results are retrieved once by the UI.

Execution mode is explicit: Rows uses QueryContext; Statement uses ExecContext for affected-row counts. Both can modify data. No SQL is automatically replayed to infer a mode. SQL tabs are connection-bound; changing the explorer schema affects new tabs only. Closed editor connections are physically discarded to prevent session/transaction state leaking into pooled metadata work.

See [build-guide.md](build-guide.md) for the system diagram, file responsibilities, execution flow, build procedure, and implementation checklist. This document defines the database and boundary constraints in more detail.

Go owns transport, credentials, sessions, execution, cancellation, and value conversion. Vue owns presentation and editor/navigation state. Wails exposes a small typed facade with generated bindings; driver objects and DSNs never cross it.

Introduce packages as needed: `internal/application` for use cases/DTOs, `internal/database` for driver/metadata/codecs, `internal/session` for lifecycle/cancellation, `internal/credentials` for OS-backed passwords, and later `internal/preferences` for general preferences. In `frontend/src`, use `components`, feature folders for connections/browser/editor/results, and a typed bridge service. Prefer Vue script/template/style single-file components. Do not create empty abstractions ahead of features.

MariaDB and MySQL use database/sql with go-sql-driver/mysql. PostgreSQL uses pgx through database/sql for connection ownership and metadata, and the pgx extended protocol for explicit single-statement execution. No ORM. Build configuration through the driver's config API. Set connection/read/write timeouts; verify TLS and never silently downgrade it. Temporary passwords stay in memory. Saved passwords live in macOS Keychain or Windows Credential Manager. A versioned local profile file contains connection metadata, opaque IDs, and a password reference flag. Go binds each vault lookup to the profile ID, host, port, username, and TLS setting. Missing or inaccessible vault items leave the profile usable with a temporary password. A separate versioned import/export format permits only connection settings and assigns a fresh local ID on import. User-submitted SQL history is local and defaults on with a workspace disclosure and a per-connection opt-out.

## PostgreSQL adapter

A PostgreSQL connection targets a database at login. The explorer browses schemas within that database. SQL editors set their own search path, and table inspection qualifies schema and table names in a read-only transaction. PostgreSQL profile credentials, history, and recovery carry engine/database identity. Legacy profiles without an engine keep their MariaDB/MySQL behavior and credential references.

PostgreSQL query results use the server’s text-format fields so exact numeric and temporal payloads stay strings. PostgreSQL `bytea` is decoded to bytes and returned as base64. Unrecognized type payloads use the unsupported tag with base64. Go applies the shared row, column, serialized-byte, and cell bounds and caps each PostgreSQL protocol message at 8 MiB. Closing a truncated response drains remaining server rows within the operation timeout. Cancellation can invalidate the dedicated editor session and reports uncertainty about writes.

Verified TLS validates the server hostname and system trust chain, with no plaintext fallback. Table previews run in a read-only transaction and apply up to eight AND-combined filters and one sort in PostgreSQL before capping rows. Contains matches literal text case-insensitively. Equals compares the exact PostgreSQL text representation, and NULL checks preserve the distinction between NULL and empty text. Go validates column names inside the read-only transaction, quotes identifiers, and binds values. Sort uses the native data type with NULLs last. Primary keys break ties and provide the default order when available. Keyed previews paginate with bounded offsets and a complete primary-key tie-breaker. Pages are independent read-only queries and can shift with concurrent writes. COPY streams are deferred.

### PostgreSQL table updates

Ordinary primary-keyed tables can stage updates to supported text, integer, boolean, numeric, date, or UUID columns. PostgreSQL input casts are allowlisted and updates verify the stored representation before committing. PostgreSQL checks column privileges and generated status. Supported keys are native integer, text, varchar, UUID, and bytea. Tables with inheritance, partitions, or rewrite rules remain read-only. Go retains the preview relation OID and column definition for revalidation, resolves draft positions to captured primary keys, and checks original edited cells byte-for-byte while holding row locks. It applies the batch in one transaction, checks deferred constraints and stored values before commit, and retains drafts when commit cannot be confirmed. Filters, sorting, and page navigation are held while drafts are pending. Insert drafts distinguish omitted fields, explicit NULL, and supplied values. Delete drafts require a supported primary key and complete original values, and compare the retained values as part of the DELETE predicate. PostgreSQL applies mixed draft batches in one transaction.

Explorer creation accepts bounded schema and table definitions and quotes identifiers and literal defaults in Go. The same renderer produces the reviewed and executed DDL. PostgreSQL enforces permissions. Versioned local preferences store default SQL execution mode and keyed table page size. Settings use atomic replacement and reject unsupported versions.

## Named saved queries

Go stores explicitly saved editor SQL in a separate versioned local plain-text file, with a name, editor schema, and run mode. Queries share the connection identity used by history, including the database for PostgreSQL. Renaming and deleting stay within that connection. Opening a saved query creates a new editor for the original schema. Saved queries have no automatic expiry and are bounded to 128 entries, 2 MiB of SQL total, and 128 KiB per query. Files contain SQL entered by the user. They contain no connection credentials supplied by Querylight.

## Query history

The SQL workspace discloses local plain-text history before the first recorded run. Go records explicit editor submissions after accepting them for execution. Browse, table apply, connection testing, and opening a history entry do not add entries. History is scoped by host, port, username, and TLS setting, and stores the editor’s initial schema, mode, submission time, and SQL. It retains at most 200 entries and 2 MiB of SQL across connections, pruning entries older than 30 days when accessed. Turning history off prevents new entries. Clear removes saved entries for that connection while preserving its setting. History never stores result rows or application-managed credentials.

## SQL recovery

Recovery is disabled by default. Opt-in stores only edited SQL tab text, its server address, schema, run mode, and an opaque tab ID in a versioned, user-local file. The file contains plain SQL text. Go bounds each tab to 128 KiB and the inventory to 32 tabs and 1 MiB of SQL. Each successful checkpoint replaces the tab’s previous copy. Explicit tab close discards it. Disconnect flushes edited tabs before closing the workspace, and restart recovers the last successful checkpoint. Turning recovery off clears saved copies and invalidates queued writes from the previous opt-in. Restoration requires a matching connected server and available schema, and opens a fresh editor session without executing SQL.

## Session lifecycle

A server profile is distinct from an editor session. Each editor owns a dedicated sql.Conn, serializing execution to preserve session variables and future transaction state. Metadata/table inspection uses separate connections. Bound sessions and concurrency. PostgreSQL transaction controls run on that editor connection and use the server-reported transaction status, including failed transactions; DDL can implicitly commit.

Proposed facade: Connect, Disconnect, ListSchemas, ListTables, InspectTable, StartExecution, GetExecutionResult, CancelExecution. Register an opaque operation ID before starting work; return it promptly. Events carry IDs/status, with result retrieval available after a missed event. Validate handle ownership and invalidate stale responses. Use contexts and close rows/connections/cancel functions on all paths and shutdown.

Cancellation can close the driver connection. Mark lost sessions unusable, report uncertain write/transaction outcomes honestly, and require explicit reconnect. Never retry user SQL automatically. Timeout/cancel is not proof a write did not happen. Errors use stable codes and safe messages without credentials, DSNs, or raw SQL in diagnostics.

## Lossless boundary

Table inspections additionally return optional TableMetadata with engine, primary-key membership, and up to 256 columns describing data type, nullability, and generated status. Arbitrary SQL results do not carry table eligibility. MariaDB/MySQL structural candidacy requires a keyed InnoDB base table. PostgreSQL uses the eligibility rules above. Column and key support are checked per draft. Apply independently revalidates the table definition and original row state. The server enforces privileges when statements execute. The final serialized inspection result is checked against the 5 MiB cap after metadata is attached.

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

MariaDB and MySQL use the same preview request and page bounds as PostgreSQL. The Go adapter validates column names against catalog metadata, quotes them, and binds filter values. Exact matching compares UTF-8 bytes. Contains lowercases both inputs and performs a literal substring comparison. Sorting uses native column values with NULLs last and a primary-key tie-breaker. Keyless objects support a bounded first page.

Editor transaction controls use PostgreSQL connection status and MariaDB's session transaction variable. For MySQL, Querylight probes the dedicated connection with a uniquely named empty savepoint around explicit transaction controls and while tracking an active transaction. It reports an ended transaction after statements such as implicit-commit DDL and treats a failed probe as unknown.

The table designer validates identifiers and column declarations in Go. PostgreSQL catalog selections resolve to quoted names on the current server. MariaDB and MySQL type and nullability changes check existing column attributes before rendering a replacement definition. Access tools use the connected account's database permissions. The account review contains a password placeholder, and the password goes to Go only when applying the account creation.

The access checklist sends selected privileges as one reviewed GRANT or REVOKE. Database-level grants on MariaDB and MySQL in wildcard mode escape literal underscores and percent signs. MySQL servers using literal database grants keep the original database name.
