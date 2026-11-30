# First workflow: desktop test checklist

This build is ready for user testing of connection → explorer → table inspection/transactional drafts → SQL execution. All three engines support keyed pagination, supported typed row operations, CSV import, and editor transaction controls. The workspace includes history, saved queries, recovery, and preferences. Explicit SQL can modify data; use only the disposable fixtures for write acceptance.

For repeatable tests of every remaining acceptance category, use the [Windows acceptance runbook](windows-acceptance.md). It maps existing/new automated coverage to exact native SQL/CSV tests and keeps the production TLS probe separate from mutating local fixtures.

## Windows acceptance report — 2026-11-30

The user reports the following workflows passed in the Windows desktop app:

| Workflow | Result |
| --- | --- |
| Saved Connections | Pass |
| Creating Tables | Pass |
| Creating Index and Keys | Pass |
| Structure View | Pass |
| Renaming Tables + Saved Query Review | Pass |
| Permissions | Pass |
| Creating Accounts | Pass |
| PostgreSQL CSV import into mock user/posts tables | Pass (user-confirmed, 2026-11-30) |
| PostgreSQL queued-post conflict, retained draft, discard and refresh | Pass (user-confirmed, 2026-11-30) |
| PostgreSQL transaction rollback and cross-session isolation | Pass (user-confirmed, 2026-11-30) |
| PostgreSQL explicit commit and cross-session visibility | Pass (user-confirmed, 2026-11-30) |
| PostgreSQL failed-transaction feedback and rollback recovery | Pass (user-confirmed, 2026-11-30) |
| PostgreSQL CSV uniqueness failure rolls back both rows; corrected import succeeds | Pass (user-confirmed with screenshots, 2026-11-30) |
| PostgreSQL table Apply Changes and Ctrl+S, verified from a separate SQL tab | Pass (user-confirmed, 2026-11-30) |
| SQL recovery restores unsent SQL without execution; default mode/page size persist after restart | Pass (user-confirmed, 2026-11-30) |
| Styled close safe focus/Escape, blocked Apply shortcut, draft/CSV retention, and confirmed exit | Pass (user-confirmed with close-dialog screenshot, 2026-11-30) |
| History recording/opt-out, saved-query restart/isolation, and saved-password/password-free sharing | Pass (user-confirmed with history screenshots, 2026-11-30) |
| MariaDB and MySQL rollback, confirmed commit, and DDL implicit-commit visibility | Pass (user-confirmed, 2026-11-30) |
| PostgreSQL exact clipboard values, slow-query cancellation, disconnect/reconnect without replay | Pass (user-confirmed, 2026-11-30) |

This is user-reported native acceptance, separate from automated checks. The original seven workflow passes did not specify engine coverage; subsequent reports explicitly cover PostgreSQL and the MariaDB/MySQL transaction sequence. The latest “All pass” applies to the seven exact numbered tests supplied in chat: CSV rollback/retry, successful table Apply, recovery/preferences, styled close, history/saved queries/sharing, MariaDB/MySQL transactions, and PostgreSQL clipboard/cancellation. The screenshots additionally show the line-3 rollback error, corrected import rows, styled close, and history enabled/disabled. Do not extend that evidence to unrequested subcases: native NULL/typed/insert/delete table-apply combinations on Windows, MariaDB/MySQL queued-update conflicts, MySQL/MariaDB CSV rollback/retry, explicit history clear, and independent network-loss/uncertain-commit behavior remain separate checks.

Additional TLS evidence (2026-11-30): the production ops-dashboard PostgreSQL Test Connection passed with system-trusted certificate and hostname verification, resolving the saved credential inside Go. It retained no session and ran only authentication, ping, and version discovery. The user subsequently enabled verified TLS on the saved connection and confirmed a native desktop connection. No production write tests ran, and no production connection settings or certificates were added to the repository. This completes the named PostgreSQL trusted-certificate connection check, not all-engine TLS acceptance.

Expanded automated coverage (2026-11-30): frontend build, Go unit tests, vet (including the opt-in test builds), all 43 Edge/model checks, and full integration passed on PostgreSQL 17.12, MariaDB 11.4.12, and MySQL 8.4.11. New live checks verify disconnect/shutdown during a slow query with an uncommitted insert, registry/session cleanup, and rollback through an independent connection, plus repeated CSV imports after atomic failure. A synthetic Windows credential entry round-tripped through the real OS adapter and was deleted. PostgreSQL certificate tests use a disposable loopback protocol fixture and child-process trust roots; they cover trusted success, untrusted CA, wrong host, expiration, and TLS refusal without OS trust changes. The [runbook](windows-acceptance.md) maps all acceptance areas to existing/new tests and exact native steps.

## Start

```powershell
Set-Location C:\projects\QueryLight
docker compose up -d --wait --wait-timeout 240
.\build\bin\querylight.exe
```

Alternatively use `wails dev` for the same application with reload. The connection manager's **MariaDB :13306** and **MySQL :13307** buttons fill the documented synthetic local credentials and disable TLS for those fixtures. Normal new connections default to verified TLS. Passwords and SQL text are not saved to disk.

## Connection and navigation

- [ ] Test Connection succeeds for each local preset and reports the expected version.
- [ ] A deliberately wrong password gives useful feedback without freezing the window.
- [ ] Connect opens the explorer and a SQL tab in querylight_test.
- [ ] Open several tables; search filters the explorer; refresh lists works.
- [ ] Open both servers and switch using the connection selector; each keeps its own tabs/results.
- [ ] Changing the explorer database does not silently change an existing SQL tab's session. The tab's database is visible above the editor; open a new SQL tab for the newly selected database.
- [ ] Click New SQL editor, then immediately change the explorer database while the editor opens. The new tab must retain the database requested at click time; subsequent new tabs use the new selection.

## Data inspection

- [x] Metadata-foundation build: grid_rows displayed its read-only explanation and fetched 500 rows on both engines in user screenshots (2026-10-15). The newer local-draft toolbar is covered by the steps below.
- [x] Open odd\`table name: toolbar explains a primary key is required for initial queued editing. User screenshots confirm the identifier-quoting fixture loads on both engines (2026-10-15).

- [ ] value_samples distinguishes NULL from empty text and preserves large integers/decimal trailing zeros.
- [ ] Click a cell to inspect its full transferred value; Copy value preserves it exactly. Binary and unsupported values are explicitly base64.
- [ ] grid_rows shows 500 rows and Result limit reached; scroll to the bottom.
- [ ] empty_table retains headers and says No rows returned.
- [ ] large_cells labels the 300000-byte payload unavailable and disables copying it as a complete value.
- [ ] temporal_edge_cases shows zero dates without normalization.
- [ ] odd\`table name opens correctly despite its embedded backtick.
- [ ] Arrow keys navigate the focused grid; horizontal scrolling reveals additional columns.

## Local table drafts

Repeat on both local presets. These steps do not apply drafts to the database.

- [ ] Open grid_rows, select the first label cell, click Edit local draft, enter multiline/Unicode text, then Queue draft. Expect a changed-cell dot/highlight, one pending row, and one changed cell.
- [ ] Edit the same cell again: counts stay at one. Restore `Synthetic row 1`: the draft disappears. Review Changes shows original and draft values without modifying the server.
- [ ] Open value_samples and edit nullable_text from NULL to empty text by unchecking NULL and leaving Draft value empty. Queue draft; confirm it displays `(empty)`. Edit it back to NULL; the draft disappears. A nonnullable text column must disable NULL.
- [ ] Primary keys, generated/unsupported and unavailable values remain read-only; supported typed edits vary by engine (see the newer engine-specific tests below). Keyless tables and SQL results remain read-only. large_cells must not offer editing its unavailable payload.
- [ ] Queue a draft, switch SQL/table tabs, switch connections, and change explorer database. Return to the original table tab; its queued draft remains. Inspector input must be queued before switching.
- [ ] Try Refresh, Close table, and Disconnect with a queued draft. Keep working preserves it. Explicitly confirm discard/refresh and verify only that tab’s drafts are removed.
- [ ] Before applying, use a separate SQL tab to verify that `SELECT label FROM querylight_test.grid_rows WHERE id=1;` still returns `Synthetic row 1` while its table draft is present.
- [ ] Select the table tab and click Apply Changes. Verify that success clears the drafts and refreshes the table with the stored text. Repeat with Ctrl+S on Windows or Cmd+S on macOS. Changing the active tab must leave its neighbor’s drafts intact.
- [ ] Change a drafted cell directly using a separate SQL tab against the disposable fixture. Apply from the table tab and verify that it reports a conflict and preserves the drafts.
- [ ] Close all SQL tabs while retaining a table draft, then close the window. Expect a Querylight-styled dialog with Keep working focused. Keep working or Escape preserves the draft; Discard and close exits without requiring disconnect. Open connections conservatively prompt even with no drafts. Repeated X clicks must not stack confirmations.
- [ ] Discard Changes asks for confirmation, restores fetched values, and clears counts. Restart does not recover drafts; nothing is persisted.

Limits: 256 KiB UTF-8 per draft cell, 256 changed cells, 1 MiB serialized drafts per tab. Validation errors retain inspector input. These initial text-draft steps are supplemented by the newer transactional apply, typed editing, insert/delete, and engine-specific sections below; the implementation now supports transactional batches on eligible tables across all three engines.

Local-draft verification (2026-10-15): frontend typecheck/build, Go unit tests/vet, live regression on MariaDB 11.4.12-MariaDB-ubu2404 and MySQL 8.4.11, twelve Playwright tests, and Windows Wails packaging passed. Three draft-model tests cover coalescing/original retention, NULL/empty, unsupported values, key availability, Unicode and bounds. The new Edge workflow test covers local changes, tab retention, review/discard, refresh/close/disconnect guards, disabled Apply, and Ctrl+S making no StartExecution calls. Browser screenshot inspected at 1280×820. Live Go tests validate the backend, not frontend draft interactions; the manual steps above remain pending, including unchanged server values and native close behavior.

Native-close bug reported and fixed (2026-10-15): Windows showed Yes/No, but the guard compared the result against a custom caption, preventing exit even after Yes. Wails' installed Windows implementation confirms native canonical responses. The guard now accepts only Yes and defaults to No. Frontend build, Go tests (including native dialog response/default regressions), go vet, Windows packaging, and diff checks passed. Desktop retest of Yes/No with an open connection remains pending; database/browser suites were not repeated for this dialog-only follow-up.


Transactional apply verification (2026-11-27): frontend build, Go tests and vet, 13 Chrome browser checks with a mocked bridge, and the arm64 macOS Wails build passed. Live tests on MariaDB 11.4.12-MariaDB-ubu2404 and MySQL 8.4.11 cover NULL versus empty text, composite keys with boundary unsigned BIGINT and binary values, concurrent case-only edits, schema drift, rollback on constraint failure, and rejection of text normalization. A fault injected at the driver boundary after each engine committed verifies uncertainty reporting and duplicate-apply prevention. The user confirmed a native macOS smoke test of applying a text draft on the local MariaDB fixture. macOS screenshots also confirm the conflict banner and retained draft in Review Changes after a competing update. Native Apply Changes on Windows remains open.

Superseding styled-close implementation (2026-10-15): the native dialog above has been replaced by the in-app Keep working / Discard and close confirmation. Frontend build, Go tests/vet, thirteen Playwright tests, Windows packaging, and diff checks passed. Go checks cover current/repeated/cancelled/stale confirmations and approved quit; Edge mocks cover safe focus, Escape, errors, duplicate events, and restoration of an underlying tab-close dialog. Screenshot inspected at 1280×820. Database integration was not repeated for this close-handshake-only change. Actual native X → Vue event → Go confirmation → shutdown cleanup, including a running query and table-only drafts, remains pending desktop acceptance.

## Upstream and styled-close reconciliation (2026-11-30)

Resolve the older styled-close stash against upstream a1edd80, retaining desktop history/saved-query storage, profiles, recovery, PostgreSQL and cross-engine operations, Structure view, and CSV import. Keep both upstream feature regressions and the close-handshake regressions. Regenerate Wails bindings rather than editing them. Source and index conflict markers are removed; no commit is made automatically.

Manual acceptance pending:

- [ ] With table drafts queued, click X. Press Ctrl/Cmd+S while the close confirmation is open: nothing applies. Keep working/Escape preserves drafts and resumes the previous dialog.
- [ ] Select a CSV, change mappings, then click X and Keep working. The file/mappings remain and import can continue. Repeat with a table creation form and insert/delete Review Changes.
- [ ] Enable SQL recovery, edit SQL, and immediately close. Discard and close must checkpoint the latest text before exit. Restart, reconnect, and restore that exact SQL without execution. Recovery-disabled close must disclose that SQL will be discarded.
- [ ] Keep working remains focused by default. Repeated X clicks do not stack close confirmations. Discard and close exits without requiring disconnect, including table-only workspaces and running SQL; cancellation must not claim rollback.

Verification on this Windows machine: frontend typecheck/build, Go tests/vet, all 34 Edge/model tests, Windows Wails 2.16.0 packaging, and working/index diff checks passed. The close regressions verify recovery flush before confirmation, checkpoint failure retaining the window, Ctrl/Cmd+S not applying behind confirmation, and CSV mapping/source retention after cancelling close. An initial browser run was interrupted by development file changes; the stable full rerun passed. The packaged output is build/bin/querylight.exe. Docker Desktop's Linux-engine pipe was absent, so live integration was not rerun. Historical October/November engine and macOS results elsewhere remain evidence for their original builds, not a native acceptance claim for this merged Windows build. The manual checks above remain pending.

## SQL editor

**Rows** mode returns a grid. **Statement** mode reports affected rows and discards result grids. Neither mode is a read-only safeguard. Choose the mode before running; SQL is executed once, never retried to discover its result type. Ctrl+Enter runs the entire editor contents as one statement; highlighted selection execution is not implemented.

Run these individually in Rows mode:

```sql
SELECT * FROM value_samples ORDER BY id;
SELECT 1 AS duplicate_name, 2 AS duplicate_name;
SELECT REPEAT('x', 100000) AS payload FROM grid_rows LIMIT 100;
```

- [ ] Run and Ctrl+Enter produce the same behavior.
- [ ] Duplicate names retain both columns, and the large result is capped with truncation feedback.
- [ ] A syntax error leaves SQL text intact and the editor session usable.
- [ ] Run `DO 1;` in Rows mode: the notice explains that SQL already ran and Statement mode is needed for affected-row counts. In Statement mode, the execution notice remains visible alongside the affected-row feedback.
- [ ] SELECT SLEEP(15) keeps the UI responsive; Cancel settles the operation and marks the lost editor session honestly. Its text remains available. New SQL session opens a fresh tab.
- [ ] Switching tabs during a query does not display its result in another tab.

To test writes without changing seeded tables, run each statement separately in **Statement** mode in the same SQL tab:

```sql
CREATE TEMPORARY TABLE querylight_manual_test (id INT PRIMARY KEY, label VARCHAR(30));
INSERT INTO querylight_manual_test VALUES (1, 'one'), (2, 'two');
UPDATE querylight_manual_test SET label = 'updated' WHERE id = 1;
DELETE FROM querylight_manual_test WHERE id = 2;
```

- [ ] The insert reports 2 affected rows; update/delete each report 1.
- [ ] Switching to Rows mode and running SELECT * FROM querylight_manual_test shows the remaining updated row.
- [ ] The temporary table is unavailable in a separate SQL session and disappears when its editor closes.

## Desktop behavior

- [ ] Layout works at 1280×820 and the minimum 900×600, including Windows display scaling.
- [ ] Resize the editor/results divider using the editor pane's lower-right resize handle.
- [ ] Window icon, minimize/restore, and clipboard work in WebView2.
- [ ] Closing a SQL tab asks before discarding text; Keep working preserves it.
- [ ] Disconnect asks before discarding tabs and cancels owned work.
- [ ] Closing the application with SQL tabs/running work shows the styled confirmation; Keep working leaves it open, Discard and close exits. If Review Changes or a tab-close confirmation was open, cancelling application close restores it. Try with a running SLEEP query as well; exit must cancel owned work without claiming rollback.
- [ ] Restart shows a clean connection manager without persisted credentials/text.

Record engine, screen scaling/window size, SQL used, expected/actual behavior, and any error message when reporting a failure. Avoid including real credentials.

User desktop evidence, 2026-10-15: Rows-mode `DO 1` displays the already-executed notice; Statement-mode `DO 1` completes with zero affected rows and its execution notice. Existing SQL 1 retains querylight_test and successfully selects value_samples after the explorer switches to information_schema; new SQL 6 uses information_schema. Screenshots establish database-context behavior but do not independently establish the precise timing of a race reproduction. Native write/cancel/clipboard/close acceptance remains pending.

Follow-up on this PC: elevated Docker inspection confirmed both fixture services healthy (the earlier API denial was sandbox access). Live integration was rerun successfully on MariaDB 11.4.12-MariaDB-ubu2404 and MySQL 8.4.11, including the new primary-key/column metadata and keyless read-only checks. Unit checks and go vet passed for the table metadata foundation. Views/non-InnoDB structural rejection has unit coverage; live view/generated-column/nontransactional editing fixtures and all actual draft application remain future work.

Table metadata delivery checks: frontend typecheck/build, all eight Edge mock tests, and Windows `wails build` also passed. Wails regenerated the DTO bindings; its generated models contain whitespace-only lines reported by `git diff --check`. These were left generator-owned per contributor instructions. User desktop screenshots confirm the new read-only explanations and successful previews on both engines: grid_rows fetched 500 rows (MariaDB 20 ms, MySQL 24 ms); the keyless identifier fixture fetched one row (MariaDB 12 ms, MySQL 16 ms). These displayed query durations are not scrolling or overall UI performance measurements. These results predate transactional apply.

## Automated verification

```powershell
npm run build --prefix frontend
go test ./...
go vet ./...
docker compose up -d --wait --wait-timeout 240
go test -tags integration ./internal/application -v
npm run test:e2e --prefix frontend
wails build
```

The tagged Go integration tests use only localhost fixture ports (including QUERYLIGHT_MARIADB_PORT/QUERYLIGHT_MYSQL_PORT overrides), synthetic credentials, and temporary write tables. Browser tests use Microsoft Edge and a deliberate Wails mock; they verify UI behavior, not the native bridge. The desktop checklist above validates that final bridge/WebView2 path. Install Edge for these browser checks; no separate Playwright browser download is required with the current channel setting.

Verified 2026-10-15: Go unit checks/vet, live integration on MariaDB 11.4.12 and MySQL 8.4.11, and six Edge UI tests passed. Manual WebView2 testing and trusted-certificate TLS fixtures remain pending. A race-detector run has not been performed.

New-PC verification, 2026-10-15 (C:\projects\QueryLight): locked frontend dependency installation, frontend typecheck/build, Go unit tests, go vet, all eight Edge mock tests, and the Windows Wails package build passed. The two additional browser regressions cover database selection during editor creation and notices for zero-column results. Node reports v24.21.0 on this PC. Docker's Linux-engine API returned permission denied during inspection; live integration tests were not rerun here while Docker initializes. Earlier engine results above are historical evidence, not current-PC validation. Native cancellation, Statement writes, connection switching, clipboard, and window-close acceptance remain pending; user reports the UI, table loading, SELECT execution, and oversized-cell labeling work.

For macOS browser regression checks with Google Chrome installed, run `QUERYLIGHT_BROWSER_CHANNEL=chrome npm run test:e2e --prefix frontend`. The default channel is Microsoft Edge. These checks mock the Wails bridge.


## Saved connections and sharing

User-confirmed on macOS with `wails dev` (2026-11-27): saved a connection with its password, exported it, deleted the saved profile, imported the file, and tested the connection after entering the password. After restarting the dev app, the saved profile reappeared and connected with the password field blank and the “Saved password” placeholder visible. Packaged-app verification and Windows Credential Manager runtime verification remain open.

1. Select the disposable MariaDB or MySQL preset. Choose **Remember password**, then **Save Connection**. Quit and relaunch Querylight, select the profile, and connect with the password field blank.
2. Export the selected connection to a fresh `.querylight-connection.json` file. Open it in a text editor and verify only connection settings are present.
3. Import the file and verify it creates a new profile with a blank password field. Enter a password and connect explicitly. Delete the test profiles afterwards.
4. To test recovery, remove the disposable profile’s vault item and try connecting with its saved password. Querylight should report the missing password and accept a temporary password or a replacement saved password.

A disposable credential round-trip can also be run independently of the GUI with `QUERYLIGHT_TEST_SYSTEM_VAULT=1 go test -tags integration -v ./internal/credentials` on macOS. In PowerShell, set `$env:QUERYLIGHT_TEST_SYSTEM_VAULT = '1'` before running the same Go command.


## SQL recovery

Packaged macOS verification (2026-11-27): user screenshots show the saved MySQL draft after restart, the exact SQL restored with an empty results pane after reconnecting, and the recovery list with no visible draft after closing the restored tab. The user also confirmed the remaining disable-and-restart check passed.

1. Start Querylight. Connect to the disposable MariaDB preset. Open **SQL settings** and enable **Recover unfinished SQL tabs**, which defaults off on a fresh installation.
2. Edit the SQL tab to contain `SELECT 'recovery smoke test';`. Leave it unexecuted and wait for **Recovery copy saved**.
3. Quit the whole app and reopen it. In **Connections**, confirm that the saved text is listed and **Restore SQL** is disabled until you reconnect to the same server.
4. Reconnect, reopen **Connections**, and click **Restore SQL**. Verify that the exact text opens in a new tab and the results pane stays empty.
5. Close the restored tab and confirm. In **Connections**, verify its saved copy is gone. Create another edited SQL tab, wait for its checkpoint, then turn recovery off in **SQL settings** and confirm. Restart and verify no recovery copies appear.


## Query history

1. Connect to a disposable fixture and verify the SQL workspace discloses plain-text history on first use. Open **History** and confirm **Keep query history** is enabled.
2. Run `SELECT 'history smoke test';`. Verify the entry appears in History under the connection.
3. Close the History dialog and verify the editor stays as it was. Reopen History and click **Open SQL** on the entry. Verify the dialog closes and the SQL opens in a new editor with an empty results pane.
4. Turn off **Keep query history**, run `SELECT 'excluded from history';`, and verify it is absent. Disconnect and reconnect to confirm the setting persists.
5. Verify the other fixture connection has a separate history. Return to the original connection, click **Clear history for this connection**, and confirm its entries disappear.


## Named saved queries

User-confirmed on macOS (2026-11-27): saved a query, opened it in a SQL tab and ran it, confirmed it did not appear under a different connection, and found it again after restarting Querylight. Rename and delete are covered by automated tests.

1. Connect to the local PostgreSQL fixture. Paste `SELECT 'latest migration';` into the editor and choose a run mode.
2. Open **Saved queries**, name it **Check latest Ops Dashboard migration**, and click **Save query**. The entry should appear under the connected workspace.
3. Quit and reopen Querylight, reconnect, and open the saved entry. Verify the dialog closes, the original SQL, schema, and run mode are preserved, and the results pane is empty.
4. Rename the entry, then delete it and confirm it disappears. On a different connection, verify the entry was never listed.


## PostgreSQL preview filters and sorting

1. Connect to **PostgreSQL :15432** and open `public.grid_rows`. Verify the default preview starts at ID 1 and is limited to 500 rows.
2. Click the **id** header twice to switch to descending order. Verify the arrow points down and ID 650 is first. Click it again to restore default order.
3. Open **Filters**, choose **id**, select **Equals (exact text)**, and enter `650`. Click **Add filter** and verify only ID 650 appears. Remove the filter and verify the default preview returns.
4. Open `value_samples`. Use **Is NULL** on `nullable_text` and **Equals (exact text)** with a blank value on `empty_text`. Verify the seeded row matches both filters. Switch the NULL check to **Is not NULL** and verify the result is empty.


## PostgreSQL transactional updates

Automated verification (2026-11-27): the frontend build, Go tests and vet, 20 browser tests, and macOS package build passed. Integration tests passed on PostgreSQL 17.12, MariaDB 11.4.12, and MySQL 8.4.11. PostgreSQL coverage includes restricted column privileges, filtered previews, conflicts, deferred constraint rollback, schema drift, and simulated loss of commit acknowledgement.

Native macOS verification (2026-11-28): the user confirmed all steps below passed. Screenshots show the conflict message and the pending edit retained in **Review Changes** after a competing update.

1. Start the local PostgreSQL fixture and connect with **PostgreSQL :15432**. If you already had a fixture volume, apply the editable sample setup with `docker compose exec -T postgres psql -U postgres -d querylight_test -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/002-editing.sql`.
2. Open `public.editable_samples`. Queue a label change for ID 1. In a separate SQL tab, query that ID to verify the original label remains on the server before apply.
3. Review and apply. Verify the draft clears and the refreshed table shows the saved value. Try changing the nullable note from NULL to empty text, then back to NULL.
4. Queue another label for ID 1. In a separate SQL tab in **Statement** mode, run `UPDATE public.editable_samples SET label = 'Changed from SQL' WHERE id = 1;`. Apply the draft without refreshing. Verify the conflict appears and the pending draft remains available in **Review Changes**.

## PostgreSQL creation, row drafts, transactions, and pagination

Use the disposable Compose fixtures. The fixture application's role may create tables in `editing_fixture` and cannot create schemas in the database.

1. Connect to local PostgreSQL as the fixture `querylight` role. Use **New schema** with a fresh test name, review the SQL, and confirm creation reports a permission error. To verify successful schema creation, connect separately as the disposable Compose `postgres` account and repeat the same steps in `querylight_test`. Confirm the explorer selects the new schema.
2. As the fixture `querylight` role, select `editing_fixture`, choose **New table**, and create `native_workflow_smoke` (use a fresh name for each run). Add a bigint primary key `id` with Identity, a nullable text column `note` with a literal default, and nullable `integer`, `boolean`, and `numeric` columns named `quantity`, `active`, and `amount`. Review the SQL before creating and open the new table from the explorer.
3. Queue three rows using **Add row**. Leave `id` on Server default for all three. For `note`, use Server default, NULL, and Value with an empty field respectively. Review the three drafts and apply them together. Confirm the refreshed table shows generated keys and all three distinct values.
4. Edit and queue typed values in the first row, including `42` for `quantity`, `t` for `active`, and `12345678901234567890.125` for `amount`. Select a cell in the second row, queue deletion, and review the updates and deletion together. Apply and verify the exact amount, updated values, and removal of only the second row. To test a conflict, queue deletion of a remaining row, modify its note through a SQL tab, and then apply the deletion. Confirm the draft remains pending and the row stays on the server.
5. In a SQL tab, select **Begin**, run `UPDATE editing_fixture.native_workflow_smoke SET note = 'transaction test' WHERE id = 1;`, then **Rollback**. Substitute the table name and generated key if yours differ. Refresh the table to verify the old value. Repeat with **Commit**, confirm the dialog, and verify the new value. Begin again and run `SELECT 1/0;`. Confirm the editor shows a failed transaction and enables Rollback. Roll back to reset the session.
6. Open `public.grid_rows` and use **Next** and **Previous**. Confirm the key changes at the page boundary and the first page returns in the same order. Sort a column and confirm the page resets. Pages are ordered by the sort column and primary-key tie-breakers. Concurrent database changes can shift page boundaries.
7. Open **SQL settings**, change the default run mode to Statement and the PostgreSQL page size to 100. Restart, reconnect, open a new SQL tab, and reopen `public.grid_rows`. Confirm the new SQL tab defaults to Statement and each keyed page shows 100 rows. Restore your preferred settings.

## Cross-engine table rename and saved SQL review

1. Connect to a disposable PostgreSQL, MariaDB, or MySQL fixture. Create a test table with a unique name and at least one row. Save a named query that selects from it, and save an unrelated query on the same connection.
2. Open the test table, switch to **Structure**, and choose **Rename table**. Enter a fresh name, choose **Review SQL**, and confirm it identifies the original table and new name. Choose **Rename table** to apply.
3. In **Review saved queries**, open the matching saved query and update its table reference. Choose **Save SQL**. Confirm the unrelated query is absent from the review.
4. Choose **Done**. Confirm the explorer and table tab show the new name and the row is intact. Open the edited query from **Saved queries** and run it manually.
5. Repeat on the other two engines.

## Cross-engine table deletion

Use a disposable fixture. Table deletion permanently removes the table and its data.

1. Open a disposable table with at least one row and save a named query that references it. Open **Structure**, choose **Delete table**, and verify the reviewed SQL identifies the intended schema and table, and the saved query appears as a possible reference.
2. Type an incorrect name and verify **Delete table** stays disabled. Cancel and refresh the preview to verify the table still exists.
3. Reopen the dialog, type the exact name, and confirm. Verify the table tab closes and the explorer no longer lists the table. Verify the saved query remains available for editing.
4. Repeat on PostgreSQL, MariaDB, and MySQL. For a dependency check, use a disposable parent table referenced by a child table’s foreign key. Verify the app reports the dependency and the parent remains.

## Create tables on MariaDB and MySQL

1. Connect to a disposable MariaDB fixture and select the `querylight_test` database. Click **New table** in the explorer.
2. Enter a fresh table name such as `create_table_smoke`. Add an `id` column using `bigint`, select **Primary key**, and choose **Auto increment** under Default. Add a nullable `note` column using `varchar(255)` with a literal default.
3. Click **Review SQL**. Confirm the SQL targets the selected database and includes the primary key, `AUTO_INCREMENT`, and `ENGINE=InnoDB`. Click **Create table** and verify it appears in the explorer.
4. In the fixture SQL editor, run `INSERT INTO create_table_smoke (id) VALUES (DEFAULT);` using your actual table name. Open or refresh the table preview and verify the generated ID and note default.
5. Repeat on the MySQL fixture and verify the existing PostgreSQL **New table** and **New schema** actions still appear on its connection.

## Cross-engine row editing

1. Open a disposable table with an auto-generated integer primary key and nullable text with a literal default. The test table from [Create tables on MariaDB and MySQL](#create-tables-on-mariadb-and-mysql) works.
2. Use **Add row** to queue three rows. Leave the key on Server default for all three. For the text column, choose Server default, NULL, and Value with a blank input respectively.
3. Open **Review Changes**, choose **Apply Changes**, and verify the generated keys and distinct text values.
4. Select a cell in one of the new rows, choose **Queue row deletion**, review, and apply. Confirm the selected row disappears.
5. On a table with a separate integer column, use **Edit local draft** to set it to `42`. Apply and verify the stored value. Repeat on the other engines.

## Cross-engine table browsing

1. Connect to the local MariaDB fixture and open `querylight_test.grid_rows`. Verify the first page starts with ID 1. Choose **Next** and verify the second page starts with ID 501 at the default 500-row setting. Choose **Previous** and verify ID 1 returns.
2. Click the **id** column twice to sort descending. Verify the first row is ID 1000. Click the header again to restore the default order.
3. Open **Filters**, select **id**, choose **equals**, and enter `999`. Verify only ID 999 appears, even though it is outside the default first page. Remove the filter and verify the preview returns to page 1.
4. Open `value_samples`. Add an **is NULL** filter on `nullable_text` and an **equals** filter with a blank value on `empty_text`. Verify only the row whose nullable field is actually NULL appears.
5. Repeat on MySQL and confirm the existing PostgreSQL controls still work. In **SQL settings**, change the page size to 100 and open a new keyed preview. Verify it shows 100 rows before restoring your preferred setting.

## Cross-engine management

1. On MariaDB and MySQL, open a SQL tab in the disposable `querylight_test` database. Create a fresh test table with an integer primary key and switch to Statement mode. Choose **Begin**, insert a row, and choose **Rollback**. Verify the row is absent. Repeat with **Commit** and verify it persists. Open a second tab and verify it has its own transaction state.
2. Begin a new transaction on either MySQL-family fixture, insert another row, and execute `ALTER TABLE your_test_table ADD COLUMN ddl_test integer;` in the same SQL tab. Verify Querylight reports that the transaction ended, disables Rollback, and the row is still present.
3. On each engine, open a disposable table and choose **Structure**. Add a nullable `varchar(40)` column, rename it, widen it to `varchar(80)`, and add an index. Review the generated SQL before each change and verify the grid refreshes. Try a PostgreSQL catalog type from the shared Create/Edit picker. For a destructive column drop, verify the dialog requires the exact column name.
4. Connect as the disposable Compose administrator and open **Permissions**. Create a fresh fixture login. For MariaDB and MySQL, use the account host reported by the database for your current connection. Review the SQL and verify the password is redacted. Use **Grant permissions** and check both `SELECT` and `INSERT` for a test table. Verify the preview contains one statement with both privileges. Apply, reopen **Permissions**, and use **Check current access** to verify both entries. Sign in as the new login using the same server address and port and read the test table. On PostgreSQL, grant schema `USAGE` before this sign-in check. Select **Revoke permissions**, check both boxes, review, and apply. Verify both grants are gone.

## Table Structure

1. Open a disposable table and switch from **Data** to **Structure**. Verify the column names, types, nullability, defaults, and existing primary key. Switch back to **Data** and confirm the row grid returns.
2. In **Structure**, choose **Add column**, open the **Type** dropdown, and select a nullable integer column named `quantity`. Verify parameterized types show the relevant controls. Review and apply the change. Use the row’s **Edit** menu to rename it. Verify both Structure and Data show the updated name.
3. Choose **Add index** and select two columns in the intended order. Verify the new index appears in **Indexes**. On a table without a key, use **Set primary key** and verify the result in **Keys and constraints**.
4. Add a numeric check from the Structure form and verify it appears under **Keys and constraints**. Use **Add foreign key** on a disposable child table to reference a compatible key on its parent. Confirm both definitions appear in Structure. Repeat on each engine.

On MariaDB and MySQL, first try referencing an integer primary key from a disposable TEXT column and verify the review identifies the incompatible types. Change the child column to the matching integer type and signedness, then retry. Existing child values must reference valid parent rows.

## CSV import into an existing table

1. On a disposable fixture, create a table with an auto-generated integer primary key, a unique text column named `label`, and a nullable text column named `note` with a literal default.
2. Open the table’s **Data** view and choose **Import CSV**. Select a UTF-8 file with the header `label,note` and two data rows such as `first,hello` and `second,`. Verify the preview, then map both columns and choose how the blank `note` should be interpreted. Leave the key unmapped.
3. Click **Review import**, verify the row count and empty-field handling, then apply. Check the generated IDs and stored values. Repeat with fresh labels and the other empty-field choices to verify NULL, empty text, and the server default remain distinct.
4. Import another file with a fresh label on line 2 and a duplicate unique label on line 3. Verify Querylight reports the failing CSV line and neither row is added.
5. Repeat on PostgreSQL, MariaDB, and MySQL. MariaDB and MySQL previews require a primary-keyed InnoDB table. This version supports comma, semicolon, or tab delimiters and up to 1,000 rows and 1 MiB per source file or mapped batch.

## Database creation

New database is a separate reviewed action on all three engines. It uses server defaults: no explicit owner/encoding/collation/template selector yet. PostgreSQL uses the connected role as owner and requires CREATEDB or superuser; database-level CREATE only permits schema creation and is not the PostgreSQL CREATEDB attribute. MariaDB/MySQL require CREATE on the target database. The UI does not grant either right automatically.

Use only local fixture servers for this test. Ordinary fixture credentials are querylight/querylight-local-only. For the successful administrator path, create a temporary connection using the same local host/port/database and plaintext fixture TLS setting, with username postgres on PostgreSQL or root on MariaDB/MySQL, and password querylight-root-local-only. Start in querylight_test; give each admin connection an obvious local name. Keep production profiles unchanged.

1. On each engine, open an SQL tab and click Begin without submitting a write. Click New database. Choose a fresh name such as ql_native_database_pg_20261130, ql_native_database_maria_20261130, or ql_native_database_mysql_20261130. If a name already exists, choose another fresh name.
2. Review SQL. Confirm that it is one quoted CREATE DATABASE for the intended server/name, with no IF NOT EXISTS or replacement. Nothing has been executed yet. Create database stays disabled for an empty or differently cased confirmation. Type the exact name, then click Create database.
3. PostgreSQL: expect a success message while the old workspace still targets querylight_test. Click Set up connection; verify the server/port/TLS and new database are prefilled, credentials are empty, and the existing profile is not changed. Enter the same local administrator username/password and explicitly Connect. Run `SELECT current_database(), current_user;` in Rows mode and verify the new database and postgres user. Switch back to the original workspace: its SQL transaction is still open and still targets querylight_test. Roll it back.
4. MariaDB/MySQL: click Done. The original Database selection remains querylight_test; the new database is now in the selector. Select it and open a new SQL tab. `SELECT DATABASE();` returns the new name. An older SQL tab still returns querylight_test and retains its open transaction until you explicitly Rollback.
5. Repeat creation using exactly the same name on the same server. Expect a useful already-exists error; the database is not replaced. Review/name remain available for correction.
6. With an account that lacks the required server/target authority, review a fresh database name and confirm. Expect a permission error and no creation. The standard local querylight role is restricted in the original fixtures; its permissions may differ if you changed them manually. The automated test creates its own restricted temporary role rather than altering yours.
7. With a table draft queued, open New database and press Ctrl/Cmd+S. No table Apply or database creation occurs. Cancel the form and verify the draft remains. Closing the app during work still uses the application close guard.
8. If creation cannot be confirmed after cancellation/transport failure, the dialog must block Create/Back and offer Check database. Presence is not proof that this request created the object. Inspect before any explicit new attempt; never assume cancellation undid DDL. Automated failure tests cover this without disconnecting user servers.

Optional cleanup: disconnect every workspace targeting a new PostgreSQL database, return to an administrator workspace on querylight_test, and explicitly run a reviewed DROP DATABASE only for the fresh database you created. For MySQL/MariaDB likewise use the original admin connection and exact fresh name. The app's new feature does not add database deletion. Keep existing fixtures and mock users/posts.

Automated evidence: unit tests cover identifier quoting/bounds, preview without execution, exact confirmation, parameter-bound case-aware inspection, server errors, cancellation/uncertainty, and one execution even on bad-connection errors. Live tests passed on PostgreSQL 17.12, MariaDB 11.4.12, and MySQL 8.4.11 with unique temporary databases/roles, duplicate rejection, restricted permission failure, explicit login to the new database, and preservation of an existing editor transaction. Full native desktop acceptance remains pending.

Database-creation delivery checks (2026-11-30): frontend typecheck/build, Go unit tests/vet, the complete three-engine integration suite, all 49 Edge/model tests, and Windows Wails packaging passed. The SQL review screenshot was inspected at 1280×820. Handwritten-file diff checks pass; Wails-generated models contain five whitespace-only-line warnings, left generator-owned per contributor instructions. Tests created/removed only uniquely named local fixture databases/roles; production was not used for database creation. No commit/push was performed.

Database creation UX follow-up (2026-11-30): labeled Connection/Server details, a separate amber Required permission note, exact-name guidance, and actionable duplicate errors were implemented. Six targeted Edge/mock flows and frontend typecheck/build passed; Go tests/vet passed. The user confirmed the revised UI looks great and database creation works on all three engines in Windows. macOS and native uncertain-outcome checks remain separate.

## Permissions and role membership

Native Windows acceptance (2026-11-30): the user approved the revised permissions layout and confirmed all workflows work across PostgreSQL, MariaDB, and MySQL. Native macOS acceptance of this revision remains separate. Use only disposable local fixtures for repeats. Use fresh names if any below already exist; never reuse production identities. Admin connections use database `querylight_test`, password `querylight-root-local-only`, and TLS off: PostgreSQL `postgres` at `127.0.0.1:15432`, MariaDB `root` at `127.0.0.1:13306`, MySQL `root` at `127.0.0.1:13307`.

1. As the local administrator, create the test table in Statement mode. PostgreSQL:

   ```sql
   CREATE TABLE editing_fixture.ql_permissions_20261130 (id integer PRIMARY KEY, note varchar(40));
   ```

   MariaDB/MySQL:

   ```sql
   CREATE TABLE querylight_test.ql_permissions_20261130 (id integer PRIMARY KEY, note varchar(40));
   ```

   Insert one row using the matching qualified name:

   ```sql
   -- PostgreSQL
   INSERT INTO editing_fixture.ql_permissions_20261130 VALUES (1, 'role access test');
   -- MariaDB/MySQL (run only this line on those engines)
   INSERT INTO querylight_test.ql_permissions_20261130 VALUES (1, 'role access test');
   ```

2. Open **Permissions → Create account**. Choose **Create group role (no login)**, name `ql_readers_20261130`. PostgreSQL/MariaDB require no group host; on MySQL enter `%` for the group host. Password is absent. Review SQL, verify the right server and role, then Apply change. Expect success without closing the manager.
3. In **Create account**, choose **Create login**, name `ql_member_20261130`, and a synthetic test password. On MariaDB/MySQL use the specific client host shown in the note (not the database server IP); record it for cleanup. Review: password is a placeholder. Apply. The password field is cleared and no permissions are added automatically.
4. Choose **Object access**, expand **Find an existing account or role**, search `ql_readers_20261130` and click the matching group. On MariaDB verify Identity type is Group role and host is absent. On MySQL verify Account host is `%`. Set scope Table; target schema `editing_fixture` on PostgreSQL or database `querylight_test` on MariaDB/MySQL; Object name `ql_permissions_20261130`. Check current access. Select only SELECT, review one GRANT statement, then Apply change. On PostgreSQL separately grant schema USAGE to this group in schema `editing_fixture` using the same review/apply steps.
5. Choose **Role membership**, find/select `ql_member_20261130` (MariaDB Identity type Login account). Check memberships: no direct memberships yet. Enter group `ql_readers_20261130` (MySQL group host `%`), action Assign role, review the group → member direction, then Apply. Check memberships again. No ADMIN OPTION should have been added. PostgreSQL should show inheritance and SET ROLE status. MariaDB/MySQL: choose Set default role for that group and review/apply separately; check again for Default role. This selection applies to new sign-ins, not existing sessions.
6. Connect through a new temporary connection as `ql_member_20261130` with its password, using the same server/port/database. In Rows mode run the matching statement:

   ```sql
   -- PostgreSQL
   SELECT * FROM editing_fixture.ql_permissions_20261130;
   -- MariaDB/MySQL
   SELECT * FROM querylight_test.ql_permissions_20261130;
   ```

   Expect the one row. Do not run both dialect examples together. No direct SELECT grant was given to the login; access came through the group. Disconnect this temporary member connection before later revocation checks.
7. PostgreSQL administrator: in Object access inspect the member's Table privileges. Expect effective SELECT access, table owner `postgres`, and no currently inherited ownership rights. Open the test table's Structure view: owner is also shown there. A data grant must not be described as permission to rename. Optional ownership-role check using only this fresh table: grant schema CREATE to the group through Object access, then as administrator run `ALTER TABLE editing_fixture.ql_permissions_20261130 OWNER TO ql_readers_20261130;`. Recheck member access: it now inherits ownership rights; Structure shows the group as owner. Do not transfer an existing user table.
8. Back in the administrator manager, choose Role membership for the member. MariaDB/MySQL: Clear default roles, review/apply, then verify Default role is gone. On all engines select Remove role for `ql_readers_20261130`, review and apply. Check memberships: the assignment is gone. Reconnect as the member with database `querylight_test`; PostgreSQL's same SELECT must now fail. MariaDB/MySQL may reject the connection itself once database access is gone; alternatively connect with an empty Database field and verify the fully qualified SELECT fails. PostgreSQL ownership rights inherited through that role must also be gone. Disconnect the member.
9. As the normal restricted fixture `querylight` account, attempt creating a fresh group role. Expect a permission error, preserved review, and no success indication. If you've manually expanded that role's authority, use a restricted test account instead. Account-directory denial on MariaDB/MySQL must explain the limitation while allowing manual identity entry. Changing a target after an access check clears old results and selected privileges. At a small window size the title and Review/Cancel remain reachable. Native close still uses the app guard.

Cleanup as the local administrator, only for the fresh objects above. PostgreSQL:

```sql
DROP TABLE editing_fixture.ql_permissions_20261130;
```

Then submit each separately in Statement mode:

```sql
DROP OWNED BY ql_readers_20261130;
```

```sql
DROP ROLE ql_member_20261130;
```

```sql
DROP ROLE ql_readers_20261130;
```

For MariaDB/MySQL, drop `querylight_test.ql_permissions_20261130`, then `DROP USER 'ql_member_20261130'@'<the exact client host recorded in step 3>';`. MariaDB group cleanup is `DROP ROLE ql_readers_20261130;`; MySQL group cleanup is `DROP ROLE 'ql_readers_20261130'@'%';`. Submit each separately. Delete only temporary connection profiles you created for this test. Keep all existing fixtures and mock users/posts intact.

Automated coverage includes quoted identities, validation, redacted login preview, one execution outside editor transactions even on driver bad-connection errors, cancellation uncertainty, restricted administrative failure, real group-based sign-in/default activation/revocation on all three engines, owner/inherited-owner metadata, stale UI checks, and unavailable account directories. Native acceptance remains distinct. Ownership transfer UI, role deletion UI, membership-option editing, PostgreSQL default privileges, and complete effective MariaDB/MySQL role/grant inventories are not implemented.

Delivery evidence (2026-11-30): frontend typecheck/build, Go unit tests/vet, all 54 Edge/mock tests, the full local integration suite, and Windows Wails packaging passed. The six targeted permission UI tests passed again after final feedback/layout refinements; expanded role integration checks verified revoked members cannot read on all engines and PostgreSQL SET-only/non-inherited membership is not treated as current ownership. Fixture versions: PostgreSQL 17.12, MariaDB 11.4.12, MySQL 8.4.11. Screenshots were inspected at 1280×820 and 800×640 with visible title/actions. Tests used only unique local synthetic tables/accounts/roles, never production. No commit or push performed.
