# Decisions

Permissions workflow revision (2026-11-30): separate Object access, Role membership, and Create account on all three engines. Add bounded optional identity lookup, group-role creation, direct membership inspection/assignment/removal, PostgreSQL ownership visibility, and separately reviewed MariaDB/MySQL default activation. Keep engine differences explicit rather than treating role assignment as active effective access. MySQL does not expose a reliable universal login-versus-role distinction, so label its directory entries Account / role. Execute permission statements once on dedicated non-editor connections; never auto-retry uncertain writes. Ownership transfer, ADMIN OPTION editing, role deletion, default privileges, and recursive/effective MySQL grant inventories remain later scope.

Database creation (2026-11-30): provide a separate reviewed action on all three engines, with exact-name confirmation and engine-native identifier quoting. Use server defaults and the current account; let the server enforce CREATE/CREATEDB rather than granting privileges automatically. Run outside editor transactions on a dedicated connection and never replay uncertain outcomes. Preserve MySQL/MariaDB tabs and refresh their database list; PostgreSQL opens a fresh credential form only after an explicit Set up connection action. No automatic reconnect or profile overwrite.

PostgreSQL daily workflows (2026-11-28): accept structured schema and table definitions, then show the Go-generated SQL before applying it. Apply queued inserts, typed changes, and original-value-checked deletes in a single batch. Use PostgreSQL session status for explicit editor transaction controls. Paginate keyed previews with bounded offsets and a complete key tie-breaker. Store default SQL mode and preview size in versioned local preferences.

PostgreSQL transactional updates (2026-11-27): enable text and NULL drafts on eligible ordinary primary-keyed tables. Check PostgreSQL column permissions and original values, bind typed keys, and verify the final stored bytes before committing. Retain drafts on conflicts and uncertain commits. Defer row insertion and deletion.

PostgreSQL preview navigation (2026-11-27): filter and sort in the server before applying the preview limits. Use bound text values for literal contains and exact text matches, explicit NULL checks, and one native-type sort with primary-key tie-breaking where available. Keep table previews read-only.

Named saved queries slice (2026-11-27): save full editor SQL with a user-assigned name, scoped to its connection and editor schema. Keep saved queries separate from expiring history and temporary recovery copies. Rename and delete in the connected workspace. Open an editable tab and wait for an explicit Run.

PostgreSQL foundation (2026-11-27): use pgx v5.13.0 with the existing Compose fixture setup and a separate PostgreSQL 17.12 service on loopback port 15432. Keep database selection at connect time and schema selection in the explorer. Read server text fields over the extended protocol, retain editor sessions, and defer table writes from the grid until a PostgreSQL editing slice.

Query history slice (2026-11-27): keep a bounded local history of submitted SQL on by default, disclose plain-text storage in the connected workspace before the first recorded run, and provide opt-out and clear per connection. Keep the SQL recovery control in the connected workspace and show available recovery copies in Connections.

SQL recovery slice (2026-11-27): opt in to bounded, plain-text checkpoints for unfinished SQL tabs. Restore explicitly into a connected workspace matching the recorded server address and schema. Discard removes a recovery copy. Turning the feature off clears all copies. Keep execution history separate.

Saved connections slice (2026-11-27): use macOS Keychain and Windows Credential Manager for optional password storage. Versioned JSON holds connection metadata and local profile IDs. Export a separate password-free connection file for teammates, and import it as a new local profile. Imported connections require an explicit connect action.

Transactional apply slice (2026-11-27): use the retained Go inspection as the source of original keys and edited values. Lock and revalidate the InnoDB table, check edited cells exactly, update the batch and verify stored values before commit. Preserve drafts and require inspection after an unconfirmed commit. Keep insert/delete and manual transactions in later slices.

Application close (2026-10-15): replace the native question dialog with the app-styled Vue confirmation. Go vetoes close until the current opaque request is explicitly confirmed, then exits through Wails shutdown. Keep working is the default; Escape cancels; repeated requests do not stack dialogs. Native window lifecycle acceptance remains distinct from browser mocks.

Local drafting slice (2026-10-15): enable bounded text/NULL drafts only on structurally eligible keyed InnoDB previews. Keep Apply disabled until Go-owned transactional application and conflict handling are implemented. Preserve immutable preview values and original keys; guard destructive navigation. Native close conservatively prompts for all open connections to cover frontend-only drafts without sending their contents to Go.

Adopted for the first implementation: go-sql-driver/mysql v1.9.3, CodeMirror 6 with MySQL syntax, and TanStack Vue Virtual (rows and columns). Live driver tests pass on both fixture engines; trusted-certificate TLS remains unvalidated. Operations use bounded polling initially. The application service owns the initial registry and metadata logic; dedicated packages can be extracted when needed. Rows/Statement execution mode is explicit and never causes automatic SQL replay.

UI direction (2026-10-15): connection manager followed by an explorer and tabbed data/SQL workspace. Queue table edits locally, then apply the active tab with Ctrl+S or Apply Changes. Keep SQL Run and explicit transaction Commit separate. Details and acceptance checklist: [ui-design.md](ui-design.md).

Initial local database fixture targets: MariaDB 11.4.12 and MySQL 8.4.11, using official Docker images in compose.yaml. Actual client compatibility, TLS, and supported-version policy still require validation.

Approved branding: the Q/light logo in assets/branding/querylight.svg (2026-10-15). Keep the current design for favicon and desktop/shortcut icons.

Settled: Querylight display name; querylight folder/repository/executable. Wails v2 + Go + Vue 3/TypeScript/Vite, with Vue single-file components. Framework selection is closed. Database ownership stays in Go behind a small typed interface. Bound results, virtualize the grid, preserve values accurately, and keep secrets outside ordinary settings/source control. Design for cancellation and transactions now.

Proposed: database/sql + go-sql-driver/mysql, CodeMirror 6, tagged string payloads, and the limits in architecture.md. Validate driver/editor/grid choices with small spikes. No virtualization or credential-store library selected yet.

Open: supported server version policy beyond the selected local fixtures, remote owner/provider/visibility, license, naming availability, later OS support. Windows is the first validation target. Keep local module querylight until hosting is decided. Defer tray integration until a background workflow justifies it.
