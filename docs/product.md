# Product scope

See [UI design and queued editing](ui-design.md) for the connection manager, connected workspace, explorer/editor navigation, and the core draft-edit → Ctrl+S/Apply Changes workflow. Table editing is a core daily-use workflow, starting with transactional updates for supported text and NULL values.

Querylight is a full-featured desktop SQL client and manager for MariaDB, MySQL, and PostgreSQL. PostgreSQL support serves teams that use it as their primary database and need approachable browsing and everyday operations. Borrow familiar workflows from HeidiSQL and TablePlus, with fewer competing controls. Naming availability has not been checked.

The first milestone is connect → browse schemas/tables → inspect bounded rows → execute one SQL statement and view results. SQL execution can change data; table browsing is read-only initially. Never execute automatically after reconnecting.

Use a schema sidebar, central editor/table tabs, and results below. Keep connect, run, cancel, and connection/schema context visible. Put occasional actions in contextual menus. Preserve editor text on errors. Distinguish loading, empty, failed, cancelled, successful, and truncated results. NULL must look different from empty text. Support keyboard navigation, visible focus, readable contrast, and non-color status indicators.

Text/NULL drafts on eligible MariaDB, MySQL, and PostgreSQL tables support review, discard, and transactional apply with conflict feedback. All three engines support server-side preview filters and sorting, with pagination on keyed tables. Later milestones cover SSH tunnels, data transfer, backup and restore, and server diagnostics. Saved connections support optional OS-backed passwords and sharing connection settings between teammates. Users can opt in to local recovery of unfinished SQL tabs. Each connected workspace has local query history, with clear and opt-out controls, and named saved queries for repeated tasks. SQL settings controls the default execution mode and keyed table preview page size. PostgreSQL supports guided schema and table creation, queued inserts and deletes, and explicit SQL transactions.

The management roadmap covers table and row operations across all three engines, including every column type the connected server supports. Permissions and account management start with PostgreSQL so teams can create a schema and grant teammates the right access from the same workspace. MariaDB and MySQL follow with their own account and privilege workflows. The target is to complete routine database workflows in the desktop app, including operations that use engine-native utilities underneath. See [milestones](milestones.md).

Reviewed database creation is available on all three engines. Users review generated SQL and retype the database name; PostgreSQL requires an authorized administrator connection and separate connection setup for the new database. Existing workspaces and editor transactions remain unchanged. Advanced database options and database deletion/configuration are later work.

Recommendation: no tray behavior initially. Minimize goes to the taskbar; closing releases sessions and exits. Add a close guard for unsaved SQL/running work/open transactions when those features exist. An opt-in tray needs an intentional background workflow first.
