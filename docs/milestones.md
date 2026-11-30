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

Text/NULL update drafts, review/discard, per-tab counts, navigation guards, and transactional apply are implemented. Fixture tests cover schema drift, concurrent changes, and rollback on both engines. All three engines support queued inserts, supported typed edits, and conflict-checked deletes on eligible tables. PostgreSQL also has explicit editor transaction controls.

Explicit transactions and table editing with reliable row identity/conflict feedback. Test DDL implicit commits, connection loss, and uncertain write outcomes. Later milestones cover SSH, data transfer, and server diagnostics.

## PostgreSQL support

PostgreSQL is the company's primary database engine. The goal is day-to-day feature parity in a workspace that managers can use without writing SQL for routine browsing and table updates. Validate usability with representative tasks such as finding a table, locating a record, updating a supported value, and reviewing changes before applying them.

1. The first workflow is implemented with saved connections, schema and table browsing, bounded row previews, dedicated SQL sessions, execution, and cancellation. Reuse the workspace and grid while adding PostgreSQL-specific connection configuration, metadata, identifier quoting, value conversion, and error handling in Go.
2. PostgreSQL 17.12 fixture tests cover authentication, TLS downgrade rejection, session isolation, cancellation, and lossless handling of numeric values, `NULL`, timestamps, `bytea`, and common PostgreSQL types. MariaDB and MySQL regression workflows remain part of validation. A trusted-certificate PostgreSQL connection remains open.
3. PostgreSQL text/NULL updates use transactional drafts, review, and conflict feedback with a restricted database role. Native macOS apply and conflict handling passed. Server-side filtering and sorting, query history, and SQL recovery are available. Supported typed edits, row deletion, and dedicated transaction controls have live fixture coverage. Native macOS table creation, row insertion, row deletion, commit, rollback, SQL error handling, and pagination passed. Preferences persistence still needs a native restart check.

### PostgreSQL creation workflows

The explorer and table-tab workflows below are implemented. Automated PostgreSQL 17.12 tests cover table creation, schema creation permission feedback, generated keys, and stored values. Keyed previews support deterministic bounded pages, and SQL settings persist defaults in a versioned preferences file. [Native test sequence](testing-m1.md#postgresql-creation-row-drafts-transactions-and-pagination)

1. **Add row** in the table tab. Queue inserts for review and transactional apply. Distinguish an omitted value that uses a server default, an explicit NULL, and an empty string. Refresh the preview after a successful insert so generated values come from PostgreSQL.
2. **Create schema** in the connected database explorer. Confirm the target database and new schema name before creation, then refresh the explorer on success.
3. **Create table** in a selected schema. Start with column names, common types, nullability, defaults, and primary keys. Review the generated DDL before applying it and surface permission or validation errors. Test against disposable fixtures and restricted roles.

## Table management across supported engines

Each table tab has Data and Structure views. Structure shows columns, defaults, keys, constraints, and indexes. Contextual forms support adding, changing, and dropping columns, composite primary keys and indexes, single-column foreign keys, and numeric checks. The shared Type dropdown uses the PostgreSQL catalog and version-aware MariaDB/MySQL type families, with fields for relevant parameters. Composite foreign keys, constraint removal, and editing columns with advanced attributes remain open. [Native Structure test](testing-m1.md#table-structure)

Table rename uses reviewed DDL and refreshes the explorer and open table tab. After a rename, Querylight offers saved queries on the current connection that mention the previous name for individual review and editing. [Native test steps](testing-m1.md#cross-engine-table-rename-and-saved-sql-review)

1. **Create and edit tables** in PostgreSQL, MariaDB, and MySQL. Guided creation supports common types on all three engines. For editing, open existing column definitions and review the generated engine-specific DDL before applying changes. Cover table and column renames, column addition and removal, type changes, defaults, nullability, keys, indexes, and constraints.
2. **Delete tables** on all three engines. Review the fully qualified target, generated SQL, and saved-query references, then type the exact table name to confirm. PostgreSQL uses RESTRICT. MariaDB and MySQL use regular DROP TABLE with engine-enforced constraints. [Native test steps](testing-m1.md#cross-engine-table-deletion)
3. **Support all valid column types** in both forms for the connected engine and server version. Use the PostgreSQL catalog for built-ins, arrays, enums, domains, composites, and installed extension types. Use version-aware MySQL and MariaDB type definitions, including engine-specific types. Support type arguments such as length, precision, and enum members. Validate against the connected server.
4. **Row management.** Reviewed row insertion, supported typed editing, and conflict-checked deletion are available on all three engines. Type-specific controls and coverage will expand with the shared table designer.

### Remaining engine parity

Server-side filters, sorting, and keyed pagination are implemented on all three engines. [Native browsing test steps](testing-m1.md#cross-engine-table-browsing)

- Verify the newly implemented MariaDB and MySQL editor transaction controls and implicit-commit feedback in the desktop app.
- Reviewed database creation is implemented for MariaDB/MySQL and as a separate PostgreSQL administrator action. It preserves current sessions and uses explicit connection setup for a new PostgreSQL database. Native Windows creation works on all three engines and the revised dialog UX passed (user-confirmed, 2026-11-30); macOS and native uncertain-outcome checks remain separate. Owner/encoding/template options and database alteration/deletion remain later scope. [Database creation tests](testing-m1.md#database-creation)
- Track feature availability per engine as the table designer, account tools, and administration workflows land.

## Permissions and account management

The revamped manager separates Object access, Role membership, and Create account. It creates password-backed logins and group roles, reviews/applies grants and revokes, and manages direct memberships on all three engines. MariaDB/MySQL default activation is a separate action. PostgreSQL checks effective access and ownership rights; MariaDB/MySQL report visible direct grants. Account lookup is bounded and remains optional when catalogs are restricted. Automated live role-based sign-in/revoke checks pass. The user approved the revised layout and confirmed the workflow works across all three engines on Windows (2026-11-30); macOS acceptance of this revision remains separate. PostgreSQL default privileges, ownership transfer, membership-option editing, and fuller grant inventories remain open. [Native permissions walkthrough](testing-m1.md#permissions-and-role-membership)

1. **PostgreSQL permissions first.** Show owner, explicit grants, and effective access, including inherited role access. Review and apply grants and revocations for databases, schemas, tables, and sequences. Verify the new-schema handoff with schema USAGE, optional CREATE, and object privileges. Treat default privileges for future objects as a separate setting.
2. **PostgreSQL role creation.** Create group roles and login roles, assign membership, and use the permission editor to grant access. Keep passwords out of SQL previews and history. Let the server enforce the connected account’s administrative authority.
3. **MariaDB and MySQL account management.** Add account creation and permission editing using each engine’s user-and-host identity and privilege model. Verify workflows with restricted and administrative fixture accounts.

## Full database client and manager

The desktop acceptance target is to provision a database, manage its objects and access, query and edit data, move data between environments, and recover a test database through the UI. Cover PostgreSQL, MariaDB, and MySQL with supported server versions recorded per workflow.

1. **Database and object management.** Create, configure, and delete databases and schemas. Browse, inspect definitions, and manage views, materialized views where supported, sequences, routines, triggers, and scheduled events where supported. Show dependencies before destructive changes. Include index and constraint management, schema comparison, and reviewed migration SQL.
2. **SQL workspace.** Add catalog-aware autocomplete, formatting, execution of selected statements and scripts, script open/save, browsable errors with source locations, bind parameters, and explain-plan views. Keep cancellation and transaction status visible. Expand dedicated transaction controls to all three engines and account for DDL that commits implicitly.
3. **Data browsing and transfer.** Extend filtering, sorting, keyed pagination, bulk edits, and clipboard workflows across engines. Insert-only CSV import into existing eligible tables supports file preview, column mapping, empty-field rules, and transactional apply. Structured formats, exports, and update-by-key imports remain planned. Preserve NULL, empty text, exact numeric values, and binary data in formats that support them. [CSV import smoke test](testing-m1.md#csv-import-into-an-existing-table)
4. **Backup and restore.** Provide guided logical backups and restores with selectable objects, progress, and restore validation. Where a workflow needs an engine-native utility, detect its version and run it through the app with logs and cancellation. Verify backups by restoring to a disposable database.
5. **Operational tools.** Show sessions, active queries, locks, and basic server and object statistics. Add permission-aware query cancellation and session termination, plus engine-specific maintenance workflows such as statistics updates and table analysis. Show the target and impact before executing administrative actions.
6. **Connection workflows.** Add SSH tunnels, certificate configuration, and connection diagnostics inside the connection manager. Preserve database TLS verification through a tunnel. Support SSH keys and agent authentication, verify host keys, keep secrets in system storage, and close tunnels when the connection ends.
7. **Release acceptance.** Run the end-to-end desktop workflow on macOS and Windows with restricted and administrative roles for all three fixture engines. Document server-version and privilege requirements in the affected workflow.

### Later SSH fixture

Use a disposable SSH gateway container on the same private Compose network as the database fixtures. Publish the gateway on loopback and connect to a database through it using a test-only SSH key and a pinned fixture host key. For the tunnel test, keep the database endpoint private to the container network so a direct connection cannot accidentally satisfy the test. Verify successful forwarding and cleanup, plus rejection of an unknown or changed host key, invalid credentials, and an unreachable database. Exercise both the SSH connection and database TLS validation independently.
