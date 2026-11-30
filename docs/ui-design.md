# UI direction and queued editing

User direction recorded 2026-10-15: design the UI around easy navigation, clear data inspection/editing, a connection manager, SQL explorer, and SQL editor. Queued table edits applied with Ctrl+S or a visible button are a core daily-use workflow. The connection manager, explorer, editor, and transactional text/NULL editing are implemented.

## Connection manager

Start with a compact connection list and a connection form: name, host, port, user, password, optional default schema, and discoverable TLS settings. Offer Test Connection and Connect, with progress and useful inline errors. Password persistence only appears once OS credential storage exists. A clear connection switcher in the workspace opens the manager again.

## Connected workspace

The explorer's New database action opens a separate server-targeted dialog on every engine. Show the connection name/address and engine-specific permission requirement. Collect only a database name in this slice; server defaults are used. Review the Go-generated CREATE DATABASE and require exact-name retyping before the explicit Create database action. Disable table Apply shortcuts while the dialog is open. Keep progress, cancellation, known server errors, and uncertain creation distinct; uncertainty blocks replay and offers Check database without implying ownership or success. MySQL/MariaDB refresh the Database selector without moving existing tabs. PostgreSQL preserves the current workspace and offers Set up connection with server/TLS/new database prefilled and empty credentials; connect/save remain explicit. Advanced owner/encoding/template controls remain later scope.

Keep one clear workspace per active connection, with its name and selected schema always visible. Preserve connection-specific tabs when switching without mixing their results or pending changes.

```text
Querylight    [Connection / schema ▾]                 New SQL
┌────────────────────┬──────────────────────────────────────┐
│ Search objects      │ users •  |  SQL 1                    │
│ Schema explorer     ├──────────────────────────────────────┤
│ ▾ database          │ Table: filter / refresh / row actions │
│   ▾ Tables          │                                      │
│     users           │ Virtualized data grid                │
│     inventory       │                                      │
│   ▸ Views           │                                      │
│                    ├──────────────────────────────────────┤
│                    │ 3 pending changes  Review  Discard    │
│                    │                    Apply Changes ^S  │
└────────────────────┴──────────────────────────────────────┘
Connected / status             fetched rows / limits / time
```

Use the approved mint Q/light identity with restrained accents, clear typography, and comfortable density. A focused row/cell should be easy to track. Support system light/dark preference when implemented; use readable contrast in both. Avoid dense permanent toolbars. Context menus expose occasional actions; common actions remain visible.

The sidebar is the SQL explorer: searchable schemas, tables, and views. Opening a table creates a data tab, with Structure discoverable within it later. SQL editor tabs place Run/Cancel above the editor and results below in a resizable pane. SQL text execution uses Ctrl+Enter; Ctrl+S never executes arbitrary editor SQL. Define editor file-save behavior separately when saved SQL files exist.

Application close uses the same styled confirmation as other destructive actions, with Keep working focused by default and an explicit Discard and close button. Escape keeps working. It covers all in-memory SQL/drafts and running work across connections, including table-only workspaces; confirming flushes enabled SQL recovery before Go cleanup. The text distinguishes recoverable SQL from discarded table drafts. Recovery errors keep the window open. Repeated X clicks do not stack close dialogs. Existing review/navigation/import/management dialogs remain mounted underneath and resume intact if close is cancelled. Apply shortcuts are blocked during confirmation. No tray behavior is introduced.

## Queued data edits

Foundation implemented 2026-10-15: table previews carry bounded Go-owned engine, primary-key membership, and column metadata (type, nullability, generated status). Primary-key membership is reported in column ordinal order, not index order. Metadata is descriptive and must never serve as write authorization.

Local draft slice (2026-10-15): selecting a supported text cell in an InnoDB base table with a complete primary key exposes Edit local draft. Queue draft stores text or explicit NULL in that tab only. Repeated edits coalesce; restoring the original removes the draft. Changed cells carry a visible dot and highlight; the tab and action bar count distinct pending rows. Review shows original versus draft values and the original row key. Discard, refresh, close, and disconnect require confirmation before losing queued drafts; tab/connection/database selection preserves them. Values typed into the inspector must be queued before switching cells/tabs. Invalid drafts retain the inspector input and show an error.

Apply Changes and Ctrl+S/Cmd+S submit the active table tab’s drafts in one transaction. The server enforces write privileges. Only CHAR/VARCHAR/TEXT variants are supported, with nullable text explicitly distinguished from empty text. Primary keys, generated columns, numeric/temporal/JSON/binary/unsupported and unavailable cells remain read-only. Insert/delete, key changes, unique-key fallback, and SQL preview remain pending. Drafts are bounded to 256 changed cells and 1 MiB serialized per table tab, with a 256 KiB UTF-8 cell limit.

Editing a table cell changes a local draft. No write happens until Apply Changes or Ctrl+S in the active table tab. The apply label avoids confusing draft submission with the SQL COMMIT command. Pending changes belong to their table tab, not to a connection-wide invisible queue.

- Highlight changed cells and label added/deleted rows; show the pending row-operation count on the tab and action bar.
- Edit NULL explicitly and distinguish it from empty text. Use an expanded editor for multiline/JSON values. Binary and unsupported/clipped values remain read-only until an accurate editor exists.
- Coalesce repeated edits to the same cell; restoring its original value removes that change. Inserting then deleting an unsaved row removes the draft operation.
- Offer Review Changes and Discard Changes. SQL preview is discoverable in review, with bound values represented safely; never inline passwords or imply preview text is the executed transport.
- Ctrl+S applies the active table tab only and consumes the shortcut so browser save does not fire. It is disabled during apply and when there are no edits or validation errors remain.
- Preserve drafts on failed apply. After success, clear only the applied draft and refresh/reconcile server values, including defaults and generated IDs.
- Closing, refreshing, paging, changing filters, or disconnecting must not silently lose drafts: preserve them by stable row identity or offer Apply / Discard / Cancel before the destructive navigation. Switching tabs can keep drafts in memory.

## Write safety and feedback

Only enable editing for a base table with a reliable primary/unique row key, sufficient permissions, and supported writable column types. Arbitrary SQL results, joins, views, generated columns, and tables without reliable row identity start read-only with a clear explanation. Do not update by visible row position or a broad predicate.

Go receives typed row operations and builds parameterized INSERT/UPDATE/DELETE statements with quoted identifiers. Revalidate schema and identifiers in Go. Retain original keys and original values for conflict detection; changing a key must still identify the original row. Use null-safe comparisons and type-aware predicates, backed by engine tests, so concurrent changes are detected. A matched/changed-row count must not be mistaken for a conflict merely because an update is a no-op.

For transactional tables in the initial edit implementation, apply the tab's batch atomically in a Go-owned transaction, checking all expected matches before commit. On validation/constraint/conflict failure, roll back the batch and retain the drafts with row-specific feedback. Report external transaction semantics honestly: triggers/nontransactional tables may prevent an absolute all-effects rollback guarantee. Initially block editing nontransactional tables rather than suggesting atomicity.

If commit acknowledgement is lost, show outcome unknown, keep the draft marked for reconciliation, and offer inspection/reload; never blindly retry. Explicit manual transaction mode is separate later work: applying a draft in that mode executes changes into the open transaction, and only a distinct Commit Transaction action commits it. Display that distinction visibly before enabling the mode.

## Delivery order and acceptance

M1 delivers the connection manager, workspace shell, explorer, read-only table grid, and SQL editor/results. Queued editing remains the next major data workflow once session/value correctness is validated; its M3 position records dependencies rather than lower product importance. Reserve UI space and state ownership now without simulating successful writes.

- [x] Record user-directed connection/explorer/editor navigation and queued-edit workflow.
- [x] Build the connection manager and connected workspace.
- [ ] Validate keyboard navigation, focus, resizing, and connection context.
- [x] Implement local text/NULL update drafts, change indicators, review, and discard (model and browser regressions passed; native acceptance pending).
- [ ] Extend drafts to insert/delete and supported additional types with lossless validation.
- [x] Make Ctrl+S/Cmd+S and Apply Changes use the same active-tab apply path.
- [ ] Prove no database changes occur while editing before apply.
- [ ] Test insert/update/delete coalescing, NULL, large values, and key changes.
- [ ] Test batch rollback, constraints, concurrent edits, stale schema, and unknown commit outcomes on both engines.
- [ ] Guard navigation and preserve drafts after errors without automatic replay.
- [ ] Keep manual SQL execution and explicit transaction commit distinct from draft application.

Database creation dialogs separate labeled Connection/Server details from an amber Required permission note. Review shows the exact confirmation name beside the input; errors appear in a bordered alert above actions. A confirmed duplicate disables creation and offers Choose another name, preserving the proposed name while clearing confirmation for a fresh review.

## Permissions and accounts

Use three workflow buttons: Object access, Role membership, and Create account. Always show the connection, server, engine and current database. Object access presents numbered Who / Where / Changes sections, plain-language privilege descriptions, pending selection counts, and an explicit read-only Check current access. Keep the selected privileges distinct from server-reported privileges: checking access must never select grants automatically. Changing identity/target clears old results and selections; late reads cannot overwrite the new target.

An optional expandable account finder shows at most 100 names/hosts and never password fields. Catalog failures explain that lookup is unavailable and leave manual entry usable. MariaDB distinguishes login accounts from hostless group roles. MySQL identifies every account/role by both name and host and avoids guessing whether a locked account is a role. Explain client host versus server address and wildcard hosts.

PostgreSQL checks show the object owner and whether the selected role currently has ownership rights, without promising every DDL prerequisite. Explain schema USAGE, sequence permissions, database CREATE versus server CREATEDB, and why SELECT/UPDATE do not authorize table rename. MariaDB/MySQL status says visible direct grants, never complete effective access. Revoking direct access may leave inherited/PUBLIC/other grants intact.

Role membership shows direct assignments and admin status; PostgreSQL also shows inheritance and SET ROLE options. MariaDB/MySQL show default-role status and offer separate reviewed default/clear-default actions, explicitly warning that this replaces the selection for future sign-ins. Assignment never silently activates a role or changes an existing editor session. Keep title/actions visible while long content scrolls. After a successful change, remain in the manager with feedback and empty password input so the next grant can be configured. SQL review carries server and recipient context, freezes the request, redacts passwords, and requires Apply change. Uncertain outcomes block Apply/Back and require inspection rather than replay.
