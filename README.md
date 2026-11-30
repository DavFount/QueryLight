# Querylight

A focused MariaDB, MySQL, and PostgreSQL desktop SQL manager built with Wails v2, Go, Vue 3, TypeScript, and Vite. Status: Connection, browsing, SQL execution, and transactional text/NULL table edits are implemented. Saved connection profiles support system-backed passwords and password-free sharing. PostgreSQL supports connection, browsing, SQL execution, and cancellation with filterable, sortable table previews and transactional edits on eligible tables. Naming availability is unchecked.

## Desktop build trust warnings

- **macOS.** Querylight builds use an ad hoc signature and ship without Apple Developer ID signing or notarization. Gatekeeper may warn about an unverified developer or block a downloaded build. [Apple’s guidance on opening apps](https://support.apple.com/en-us/102445)
- **Windows.** Querylight builds are unsigned. Microsoft Defender SmartScreen may flag a downloaded build as unrecognized. Managed devices may block it under organization policy. [Microsoft’s guidance on SmartScreen](https://learn.microsoft.com/windows/apps/package-and-deploy/smartscreen-reputation)

Only run a build you obtained from a source you trust.

## Development

Start with the [architecture and build guide with completion checklist](docs/build-guide.md) for setup, implementation order, validation, and remaining work.

Run from the repository root:

~~~powershell
npm ci --prefix frontend
wails dev
npm run build --prefix frontend
go test ./...
go vet ./...
wails build
~~~

Build frontend before Go checks because Go embeds frontend/dist. Desktop output goes to build/bin. Do not scaffold again. Browser-only Vite cannot exercise the Go bridge.

Verified 2026-10-15: Windows amd64, Wails 2.16.0, Go 1.27.2, Node 24.22.0. User reports npm 11.19.1, WebView2 and Wails Doctor passing. go.mod declares Go 1.25.0; Wails is pinned to 2.16.0. Commit dependency lockfiles.

## Structure and plans

Start with the [desktop test checklist](docs/testing-m1.md) to try the first working build and reproduce automated checks.

The [UI design](docs/ui-design.md) specifies the connection manager, explorer/editor workspace, and queued table editing with Ctrl+S.

In a table tab on any supported engine, use **Filters** to combine conditions and click a column header to cycle ascending, descending, and default order. The server applies both before fetching bounded pages. Keyed tables support **Previous** and **Next**. [Preview test steps](docs/testing-m1.md#cross-engine-table-browsing)

Eligible table previews on PostgreSQL, MariaDB, and MySQL support queued inserts, conflict-checked deletes, and edits to supported text and typed values. Add row distinguishes server defaults, explicit NULL, and empty text. Drafts use changed-cell markers, pending row counts, Review, and Discard. Use Apply Changes, Ctrl+S, or Cmd+S to submit the active table tab’s drafts as one transaction. A successful apply refreshes the preview. Drafts remain in memory per tab; refresh, close, disconnect, and native exit guard their loss. See the [local draft test steps](docs/testing-m1.md#local-table-drafts). Structural eligibility does not imply write permission.

Use **Import CSV** in an eligible table’s Data view to preview and map a UTF-8 file, then insert the reviewed rows as one transaction. [CSV import test steps](docs/testing-m1.md#csv-import-into-an-existing-table)

Use **New table** in the explorer on any supported engine, or **New schema** on PostgreSQL, to review generated SQL before creation. PostgreSQL SQL tabs have **Begin**, **Commit**, and **Rollback** controls for their dedicated session. **SQL settings** sets the default execution mode and page size for new keyed table previews. [Desktop test steps](docs/testing-m1.md#postgresql-creation-row-drafts-transactions-and-pagination)

Use **New database** on any supported engine to review Go-generated SQL, then retype the name before creation. MariaDB/MySQL refresh the Database selector; PostgreSQL offers a separate connection setup without changing the current workspace. Creation uses server defaults and the connected account's permissions. [Database creation tests](docs/testing-m1.md#database-creation)

Open **Permissions** to choose **Object access**, **Role membership**, or **Create account**. Search visible accounts or enter an exact identity, inspect current privileges, and review each grant/revoke before applying. Group roles and membership are supported on all three engines, with separate default-role activation on MariaDB/MySQL. PostgreSQL shows object ownership separately from data privileges. [Permissions walkthrough](docs/testing-m1.md#permissions-and-role-membership)

In **Connections**, enter the connection settings and click **Save Connection**. Select **Remember password** to use macOS Keychain or Windows Credential Manager. Select a saved connection and use **Export…** to create a shareable `.querylight-connection.json` file. Your teammate can use **Import…** and enter their own password. The file includes server and username details, so share it with the intended team.

To keep unfinished SQL after restarting, open **SQL settings** in the connected SQL workspace and enable **Recover unfinished SQL tabs**. Querylight saves edited SQL as local plain text. After restarting, connect to the original server and open **Connections → Restore SQL**. Turning recovery off clears its saved copies. [SQL recovery test steps](docs/testing-m1.md#sql-recovery)

Open **History** in the connected SQL workspace to review submitted queries or clear that connection’s history in a separate dialog. **Open SQL** opens the query as editable text and closes the dialog. Query history is on by default and stores the full SQL as plain text, including values you type. Use **Keep query history** to opt out per connection. [Query history test steps](docs/testing-m1.md#query-history)

Use **Saved queries** in the connected SQL workspace to name the current SQL and return to it later. Saved queries are stored locally as plain text and keep their connection, schema, and run mode. **Open SQL** opens an editable tab. Select **Run** when ready. [Saved query test steps](docs/testing-m1.md#named-saved-queries)

For the local MariaDB, MySQL, and PostgreSQL fixtures, see [database testing](docs/database-testing.md). Start all three with `docker compose up -d --wait --wait-timeout 240`.

main.go configures the desktop; app.go exposes the typed application facade. internal/application owns database connections, editor sessions, metadata, and operations; internal/database contains value conversion and identifier quoting. frontend/src holds the Vue workspace, editor, grid, and bridge adapter; frontend/wailsjs holds generated bindings. build holds icons and packaging inputs.

Read [product](docs/product.md), [architecture](docs/architecture.md), [milestones](docs/milestones.md), [decisions](docs/decisions.md), [repository setup](docs/repository.md), and [branding](docs/branding.md).

An origin remote points to https://github.com/DavFount/QueryLight.git; ownership/visibility and naming still need confirmation. No license is selected. Never commit credentials, real connection profiles, SQL history, or database data.

