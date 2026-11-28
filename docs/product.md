# Product scope

See [UI design and queued editing](ui-design.md) for the connection manager, connected workspace, explorer/editor navigation, and the core draft-edit → Ctrl+S/Apply Changes workflow. Table editing is a core daily-use workflow, starting with transactional updates for supported text and NULL values.

Querylight is a focused desktop SQL manager for MariaDB, MySQL, and PostgreSQL. PostgreSQL support serves teams that use it as their primary database and need approachable browsing and everyday operations. Borrow familiar workflows from HeidiSQL and TablePlus, with fewer competing controls. Naming availability has not been checked.

The first milestone is connect → browse schemas/tables → inspect bounded rows → execute one SQL statement and view results. SQL execution can change data; table browsing is read-only initially. Never execute automatically after reconnecting.

Use a schema sidebar, central editor/table tabs, and results below. Keep connect, run, cancel, and connection/schema context visible. Put occasional actions in contextual menus. Preserve editor text on errors. Distinguish loading, empty, failed, cancelled, successful, and truncated results. NULL must look different from empty text. Support keyboard navigation, visible focus, readable contrast, and non-color status indicators.

Text/NULL drafts on eligible MariaDB, MySQL, and PostgreSQL tables support review, discard, and transactional apply with conflict feedback. PostgreSQL previews support server-side filtering and sorting. Defer SSH tunnels, exports, advanced administration, and server monitoring. Saved connections support optional OS-backed passwords and sharing connection settings between teammates. Users can opt in to local recovery of unfinished SQL tabs. Each connected workspace has local query history, with clear and opt-out controls, and named saved queries for repeated tasks. General preferences remain later scope.

Recommendation: no tray behavior initially. Minimize goes to the taskbar; closing releases sessions and exits. Add a close guard for unsaved SQL/running work/open transactions when those features exist. An opt-in tray needs an intentional background workflow first.
