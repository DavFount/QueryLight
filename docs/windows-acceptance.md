# Windows acceptance runbook

Use this with [the main test checklist](testing-m1.md). Record the date, executable/commit, engine/version, and actual result for each case. A browser mock pass, a live driver pass, and a native WebView2 pass are different evidence. The existing seven user-reported Windows passes remain recorded separately.

## Native follow-up results — 2026-11-30

The user confirmed all seven numbered chat tests passed: PostgreSQL CSV duplicate-name rollback and corrected import; posts body Apply Changes and Ctrl+S verified from a separate SQL tab; SQL recovery/default mode/page-size restart; styled close focus/Escape/draft preservation/blocked Apply/CSV retention/exit; history opt-out, saved-query restart/isolation and connection/password-free sharing; MariaDB/MySQL rollback/commit/implicit DDL commit; PostgreSQL exact clipboard values and slow-query Cancel/Disconnect/reconnect without replay. Screenshots corroborate the CSV error/corrected rows, styled close and history enabled/disabled states.

This closes those exact native cases, not every broader A–J subcase. Still open on Windows: additional NULL/typed/insert/delete apply combinations, MariaDB/MySQL queued-update conflict and CSV rollback/retry, explicit history clearing, and independent network-loss/unknown-commit acceptance. Existing automated coverage remains separate.

## Automated coverage and commands

Recorded 2026-11-30: frontend typecheck/build, Go unit tests, vet including integration/livetls/nativeacceptance paths, all 43 Edge/model checks, and the complete local live suite passed. Recorded server versions: PostgreSQL 17.12 (Debian 17.12-1.pgdg12+1), MariaDB 11.4.12-MariaDB-ubu2404, MySQL 8.4.11. The native Windows vault test passed and removed its synthetic item. Production PostgreSQL verified Test Connection passed separately, followed by user-confirmed native connection. Full native cases A–J remain open unless separately recorded in the main checklist; automated coverage does not check them off.

The Windows Wails package also built successfully as build/bin/querylight.exe; final diff checks passed. No automatic commit or push was performed.

Run from C:\projects\QueryLight. Build the frontend before Go checks. Start the three disposable fixtures without resetting volumes containing your work.

```powershell
npm run build --prefix frontend
go test ./...
go vet ./...
docker compose up -d --wait --wait-timeout 240
go test -tags integration ./internal/application -v
npm run test:e2e --prefix frontend
go test -tags nativeacceptance ./internal/credentials -v
wails build
```

The nativeacceptance command creates, reads, replaces, and deletes only a fresh synthetic OS vault entry. It never reads existing user passwords. It verifies the actual Windows Credential Manager adapter, not the complete GUI/restart flow.

| Acceptance area | Automated evidence | Native check still required |
| --- | --- | --- |
| Updates, inserts, deletes, NULL/empty, conflicts | table_apply, postgres_apply, table_rename integration; draft model and workspace browser tests | A–B below on each engine |
| Begin/Commit/Rollback, SQL failure, implicit DDL commit | management and postgres_workflows integration; per-engine browser transaction tests | C |
| CSV success, repeat import, atomic rollback, uncertainty | management integration (all three engines); per-engine browser failure tests | D |
| SQL recovery, settings restart | recovery/preferences Go storage tests; browser reload/close checkpoint tests | E |
| Styled close/default focus/Escape, stale requests | app close-guard tests; workspace close/recovery/CSV tests | F |
| Profiles/password-free sharing/credential failures | profiles tests with fake vault; browser profile test; opt-in real OS vault test | G |
| History opt-out/clear, saved-query scope/restart | history/saved_queries Go storage tests; workspace browser tests | H |
| Cancel/disconnect/shutdown, lost sessions, no replay | integration workflow tests; lifecycle acceptance integration; browser disconnect tests | I |
| Exact clipboard values and failure feedback | codec tests; browser exact integer/decimal/multiline copy and failure tests | J |
| Verified TLS / invalid certificates / no downgrade | PostgreSQL loopback protocol fixture with an isolated disposable CA; PostgreSQL/MySQL config tests; optional live probe | K |

The PostgreSQL TLS fixture exercises the actual application Test Connection path with encrypted protocol messages, trusted success, unknown CA, hostname mismatch, expiration, and server TLS refusal. Its CA is trusted only in child test processes; it does not install anything in Windows or stand in for a real PostgreSQL server. MySQL configuration checks do not claim a live trusted-MySQL certificate pass.

## A. Create isolated manual data

Use only the local presets. Select editing_fixture for PostgreSQL or querylight_test for MariaDB/MySQL, then open a new SQL tab so its schema matches. The following names are reserved for this run. If they already exist, use a fresh suffix consistently; do not drop pre-existing work. Run each SQL statement separately in Statement mode.

PostgreSQL:

```sql
CREATE TABLE ql_acceptance_20261130 (
    id bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    label varchar(80) UNIQUE,
    note varchar(80) DEFAULT 'server',
    quantity integer NOT NULL DEFAULT 0
);
```

MariaDB/MySQL:

```sql
CREATE TABLE ql_acceptance_20261130 (
    id bigint AUTO_INCREMENT PRIMARY KEY,
    label varchar(80) UNIQUE,
    note varchar(80) DEFAULT 'server',
    quantity integer NOT NULL DEFAULT 0
) ENGINE=InnoDB;
```

Then, on each engine:

```sql
INSERT INTO ql_acceptance_20261130 (label, note)
VALUES ('one', NULL), ('two', ''), ('three', 'original');
```

Refresh the explorer, open that table, and confirm three rows. Leave existing users/posts tables untouched.

## B. Draft updates, NULL, inserts/deletes, and conflict

Windows PostgreSQL conflict path passed (user-confirmed, 2026-11-30): a queued post-body edit conflicts with a committed competing SQL update; Review retains the draft; discard/refresh reveals the server change. This does not check off every NULL/insert/delete or successful table-apply subcase below.

1. Change row one's note from NULL to empty text. Queue draft. Expect `(empty)` and one pending row; a separate Rows-mode `SELECT note FROM ql_acceptance_20261130 WHERE label='one';` must still return NULL. Review must distinguish original NULL from empty text.
2. Apply Changes. Expect counts to clear and refresh to show empty text. Draft NULL again and use Ctrl+S; verify the server returns NULL. SQL Run and table Apply remain distinct.
3. Add a row with label `added`, leave quantity omitted for its server default, and leave note omitted. Review and Apply. Verify generated id, quantity 0 and note `server`. Identity sequence gaps are valid after failed/rolled-back work.
4. Queue deletion of that new row. Review must show its original values; apply and confirm only that row disappeared.
5. Draft row three's note as `my draft` without applying. In a separate SQL tab, run:

```sql
UPDATE ql_acceptance_20261130 SET note='outside-change' WHERE label='three';
```

6. Apply from the table. Expect a conflict, retained draft and Review Changes still available. Do not retry blindly. Discard, refresh, and verify `outside-change`.
7. Leave a draft on one table, switch tabs/connections, and return. Only the active table's Apply path may submit changes. Refresh/close/disconnect must ask before discarding.

## C. Transactions and failure recovery

Windows PostgreSQL rollback, cross-session isolation, explicit commit visibility, and failed-transaction recovery passed (user-confirmed, 2026-11-30). The MariaDB/MySQL implicit-DDL-commit check remains separate.

1. In one SQL tab select Statement mode and click Begin. Run the following, then Rollback:

```sql
INSERT INTO ql_acceptance_20261130 (label) VALUES ('rolled-back');
```

2. In Rows mode verify `SELECT * FROM ql_acceptance_20261130 WHERE label='rolled-back';` returns no rows. A separate SQL tab must also return no rows.
3. Begin, insert label `committed`, click Commit and explicitly confirm Commit transaction. A separate SQL tab must see that row.
4. Begin and submit `SELEC 1;`. SQL text must remain. PostgreSQL must show a failed transaction and require Rollback. MariaDB/MySQL must preserve the usable session and permit explicit rollback. After rollback, `SELECT 1;` succeeds.
5. MariaDB/MySQL only: Begin, insert label `implicit-write`, then run:

```sql
CREATE TABLE ql_implicit_20261130 (id integer PRIMARY KEY);
```

Expect implicit-commit feedback and no open transaction. A separate SQL tab must see `implicit-write`; a later Rollback cannot undo the implicit commit. Do this only with the fresh test table name.

## D. CSV success, repeated import, and rollback

Native Windows PostgreSQL import into the user's mock users/posts tables passed, followed by a line-3 duplicate-name failure that rolled back both rows and a corrected import that added the expected two rows (user-confirmed with screenshots, 2026-11-30). Native MariaDB/MySQL rollback/repeat acceptance remains separate.

Save the following as a local UTF-8 CSV, then Import CSV into the acceptance table. Map label to label, note to note, and quantity to quantity. Use the explicit NULL rule for an empty note.

```csv
label,note,quantity
qa_csv_A,"quoted, comma",1
qa_csv_B,,2
```

Expect two rows, preserved quoted comma, generated ids, and NULL for B's note. Then import:

```csv
label,note,quantity
qa_csv_rollback,new row,3
qa_csv_A,duplicate label,4
```

Expect a line-3 uniqueness error and a fully rolled-back batch: A and B still exist and qa_csv_rollback does not. Correct the labels to qa_csv_C and qa_csv_D and import again; expect two additional rows. Repeat on all three engines.

Automated fault tests cover uncertain commit results and browser retry blocking. Do not simulate uncertainty by disconnecting production or killing a production server.

## E. SQL recovery and preferences

1. Enable Recover unfinished SQL tabs. Type `SELECT 'latest unsent text';`, then immediately close and confirm Discard and close. Restart, reconnect, restore the recovery copy, and verify the exact text returns without execution.
2. Disable recovery, accept removal, restart, and verify no recovery copies remain.
3. Set default run mode to Statement and rows per new page to 100. Existing SQL tab modes must remain unchanged. Restart. A new SQL tab uses Statement and a newly opened keyed preview uses 100 rows. Restore preferred defaults afterward.

## F. Styled close and pending work

1. Queue a table draft, close the SQL tabs, and click X. Keep working must be focused. Escape or Keep working preserves the table draft; repeated X clicks do not stack close confirmations.
2. While the close dialog is visible, Ctrl+S must not apply. Discard and close exits without disconnecting first.
3. Open CSV import, choose a file/change mappings, click X and Keep working. The CSV source and mappings remain. Repeat while Review Changes is open, including inserted/deleted rows.
4. Repeat close during a local slow query (I). Confirmed exit must settle promptly and release owned connections. A cancelled write must never be described as definitely rolled back merely because it was cancelled.

## G. Saved profiles and Windows credentials

1. Save only a local fixture connection with Remember password. Restart the packaged app and reconnect using the saved password. A missing/locked vault item must produce feedback or permit entry of a temporary password.
2. Export that profile, inspect the file privately, and confirm it contains connection settings but no password or credential reference. Import as a new local profile; it must require a password and an explicit connect action.
3. Delete the imported test copy. Keep real profiles intact. The tagged nativeacceptance test separately verifies the real vault adapter with its own unique synthetic entry.

## H. History and named saved queries

1. Submit `SELECT 'history acceptance';`, open History, and verify the entry. Open SQL must create editable text without execution. Disable history, run `SELECT 'not recorded';`, and verify it is absent. Clear history only for the local fixture connection.
2. Save `SELECT 'saved acceptance';` as a named query. Restart/reconnect, open it, and verify exact SQL/mode with no automatic execution. Verify a different engine/server/database context does not show it. Rename and delete this test query.

## I. Cancel, disconnect, cleanup, and no replay

Use `SELECT pg_sleep(15);` on PostgreSQL or `SELECT SLEEP(15);` on MariaDB/MySQL. Start it in Rows mode, type or switch tabs, then Cancel. The UI stays responsive; SQL text remains; a lost session is clearly unusable until a new SQL tab is opened. Repeat with Disconnect during work, accept the confirmation, and reconnect. Neither query nor write is replayed.

The live lifecycle test additionally starts an uncommitted insert on a uniquely named disposable table, starts a slow query, disconnects/shuts down, verifies empty ownership registries and a closed editor, and checks through an independent observer that the uncommitted row did not survive.

## J. Clipboard and exact values

Copy an unsigned BIGINT/DECIMAL fixture value, NULL, empty text, Unicode/multiline text, and supported binary base64 into a plain-text editor. Compare exact payloads, decimal scale and line breaks. Unavailable cells cannot be copied as complete values. The browser test simulates native clipboard failure and verifies the selectable-value fallback; it does not prove Windows clipboard transport.

## K. Trusted TLS: production connection probe only

The ops-dashboard endpoint is production PostgreSQL on the user's Linux host. Its only acceptance probe is verified Test Connection: authentication, ping, and version discovery. Do not run integration, editing, CSV, transaction, or lifecycle fixtures against it.

The user installed their server certificate in CurrentUser Root and confirmed that the saved profile connects with verified TLS enabled. A separate Go Test Connection probe also passed on 2026-11-30. Real hostnames, profile IDs, credentials, and certificate files stay outside the repository. A server change requires a fresh probe; these results are not permanent trust guarantees.

Optional repeat using an existing saved profile (resolve its password inside Go; the test does not rewrite the profile):

```powershell
$env:QUERYLIGHT_TLS_PROFILE_ID = '<your local profile id>'
try {
    go test -tags livetls ./internal/application -run '^TestLiveTrustedTLSConnection$' -count=1 -v
} finally {
    Remove-Item Env:QUERYLIGHT_TLS_PROFILE_ID -ErrorAction SilentlyContinue
}
```

Alternatively, set QUERYLIGHT_TLS_ENGINE (postgresql or mysql), HOST, PORT, USER, DATABASE, and PASSWORD locally using the QUERYLIGHT_TLS_ prefix. Never put a real password in a command argument, committed file, or chat. The test forces verified TLS and retains no session; without configuration it skips. The livetls tag is separate from the mutating integration suite. For normal app connections, enable Use verified TLS in the saved profile too. Trusted live MariaDB/MySQL TLS remains a separate check.

## L. Database creation

Native Windows database creation works on PostgreSQL, MariaDB, and MySQL, and the revised confirmation/duplicate-error UI looks good (user-confirmed, 2026-11-30). The [database creation native test](testing-m1.md#database-creation) remains the repeatable runbook; cancellation/uncertain-outcome and macOS checks are separate. The first version uses server defaults; advanced owner/encoding/template settings and database deletion/configuration remain later work.

## M. Revamped permissions and role membership

Follow the [exact permissions walkthrough](testing-m1.md#permissions-and-role-membership) using fresh local accounts/roles/tables on all three fixtures. Check optional account lookup/manual entry, ownership versus privileges, group creation, role assignment, separate MariaDB/MySQL default activation, a fresh login that reads through the role, and loss of access after membership removal. The user approved the revised layout and confirmed this workflow works across all three engines on Windows (2026-11-30). This supersedes the earlier Permissions/Creating Accounts acceptance for the previous UI; macOS acceptance of the revision remains separate.

## Cleanup and result recording

After all checks, discard remaining drafts and close test transactions. Drop only the fresh acceptance tables you created, using separately reviewed statements. Delete only the synthetic CSV files, test saved-query/profile copies, and recovery/history entries for the fixtures. Keep existing fixture and users/posts data.

Record Pass/Fail separately for PostgreSQL, MariaDB, and MySQL. Include the error and reproduction on failure; keep credentials and result contents out of reports. Check off native acceptance only after performing the native steps.
