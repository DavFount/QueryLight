# Milestones and acceptance

Track completed and remaining tasks in the [build guide checklist](build-guide.md#delivery-checklist). The acceptance requirements below remain the milestone gates; a successful scaffold build does not satisfy M1.

## M0: foundation

Inspect scaffold, initialize local Git, document product/architecture/commands/decisions/contributor instructions, and supply branding assets. No substantial database implementation. Remote setup awaits hosting details.

## M1: first complete workflow

Implementation is ready for [desktop acceptance testing](testing-m1.md). Automated driver/integration and browser UI checks pass; native WebView2 behavior, trusted TLS, and performance measurements are still acceptance work. Table inspection is a first-page preview, without pagination.

1. Compatibility spike: select exact MariaDB/MySQL fixture versions; validate driver, lossless codec, TLS, dedicated sessions, and cancellation.
2. Temporary connection form/session registry: success, bad authentication, unreachable server, timeout, disconnect, reconnect. No password persistence yet.
3. Schema/table browser and bounded inspection: permitted objects, unusual identifiers, loading/empty/error states, explicit row limits.
4. SQL editor/execution: validate CodeMirror 6; execute one statement explicitly; show typed results or affected rows, duration, errors, and cancel.
5. Virtualized results and lifecycle hardening: wide tables, bounded memory, repeated runs, disconnect during execution, shutdown cleanup.

Acceptance requires recorded versions of both database engines. Fixtures cover NULL vs empty, signed/unsigned BIGINT boundaries, DECIMAL trailing zeros, fractional/zero dates, JSON, binary zero bytes, Unicode, duplicate column names, empty results, and oversized cells. Copying complete supported values preserves their payload. Demonstrate row/byte caps and clear clipping/truncation feedback.

Cancel a slow query while typing: UI stays usable, operation settles, lost session is marked. Late results cannot overwrite newer runs. Failed SQL preserves editor text. Explicit writes show affected rows; cancellation never claims rollback. Verify session variables stay on their editor connection.

Demonstrate responsive scrolling of a 500-row wide result on the recorded Windows machine; capture measurements before setting stricter performance budgets. Run wails dev and the packaged executable with WebView2. Mocks/frontend builds alone do not prove database compatibility or desktop behavior.

## M2: daily-use persistence

Saved connection metadata, optional OS-backed passwords, and password-free profile import/export are implemented. Verify native GUI persistence and sharing on macOS and Windows. Opt-in SQL recovery stores unfinished editor text locally and restores it as editable text. Connected workspaces provide local query history with a first-use disclosure, per-connection opt-out, retention, and deletion. General preferences remain pending.

Named saved queries are implemented in the connected workspace. Save SQL intentionally for repeated tasks, such as checking the latest applied migration before deploying the operations dashboard. Keep the saved text and its connection and database context locally, with rename and delete actions. Opening a saved query puts it in an editable tab and waits for an explicit Run. Saved queries stay available until removed.

## M3: controlled editing

Prioritize the [queued table editing workflow](ui-design.md): local drafts, visible pending changes, review/discard, and Ctrl+S/Apply Changes. Ship transactional batch application and conflict feedback before broader manual transaction controls.

Text/NULL update drafts, review/discard, per-tab counts, navigation guards, and transactional apply are implemented. Fixture tests cover schema drift, concurrent changes, and rollback on both engines. Native apply acceptance, inserts/deletes, and additional types remain pending.

Explicit transactions and table editing with reliable row identity/conflict feedback. Test DDL implicit commits, connection loss, and uncertain write outcomes. SSH, export, and administration need separate scope decisions.

## PostgreSQL support

PostgreSQL is the company's primary database engine. The goal is day-to-day feature parity in a workspace that managers can use without writing SQL for routine browsing and table updates. Validate usability with representative tasks such as finding a table, locating a record, updating a supported value, and reviewing changes before applying them.

1. The first workflow is implemented with saved connections, schema and table browsing, bounded row previews, dedicated SQL sessions, execution, and cancellation. Reuse the workspace and grid while adding PostgreSQL-specific connection configuration, metadata, identifier quoting, value conversion, and error handling in Go.
2. PostgreSQL 17.12 fixture tests cover authentication, TLS downgrade rejection, session isolation, cancellation, and lossless handling of numeric values, `NULL`, timestamps, `bytea`, and common PostgreSQL types. MariaDB and MySQL regression workflows remain part of validation. Native PostgreSQL acceptance and a trusted-certificate connection remain open.
3. PostgreSQL text/NULL updates use transactional drafts, review, and conflict feedback with a restricted database role. Native macOS apply and conflict handling passed. Server-side filtering and sorting, query history, and SQL recovery are available. Extend supported value types and row deletion as separate slices with their own acceptance tests.

### PostgreSQL creation workflows

1. **Add row** in the table tab. Queue inserts for review and transactional apply. Distinguish an omitted value that uses a server default, an explicit NULL, and an empty string. Refresh the preview after a successful insert so generated values come from PostgreSQL.
2. **Create schema** in the connected database explorer. Confirm the target database and new schema name before creation, then refresh the explorer on success.
3. **Create table** in a selected schema. Start with column names, common types, nullability, defaults, and primary keys. Review the generated DDL before applying it and surface permission or validation errors. Test against disposable fixtures and restricted roles.
