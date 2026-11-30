import { expect, test, type Page } from '@playwright/test'

// Deliberate browser-only Wails mock. Go integration tests exercise real engines;
// these checks cover UI state, virtualization, focus, and stale response guards.
async function bridge(page: Page) {
  await page.addInitScript(() => {
    let next = 0
    const operations = new Map<string, any>()
    const editors = new Map<string, string>()
    const transactions = new Map<string, string>()
    const postgresConnections = new Set<string>()
    const mariaConnections = new Set<string>()
    const createdDatabases = new Set<string>()
    const tableNames = ['grid_rows', 'value_samples', 'empty_table', 'wide_table', 'large_cells', 'editable_samples']
    const savedLabels = new Map<number, string>()
    const profiles = new Map<string, any>()
    let exported: any
    const cell = (value: string, kind = 'text') => ({
      kind,
      value,
      unavailable: false,
      byteLength: value.length,
    })
    const column = (name: string, type = 'VARCHAR') => ({
      name,
      type,
      nullable: false,
      nullableKnown: true,
    })
    const rows = (count: number) => ({
      columns: [column('id', 'INT'), column('label')],
      rows: Array.from({ length: count }, (_, i) => [
        cell(String(i + 1), 'integer'),
        cell(savedLabels.get(i) ?? `Synthetic row ${i + 1}`),
      ]),
      truncated: count === 500,
      notice: '',
      affectedRows: '',
      elapsedMS: 12,
    })
    const connection = (cfg: any) => {
      const id = `connection-${++next}`
      const engine = cfg.engine || 'mysql'
      if (engine === 'postgresql') postgresConnections.add(id)
      if (cfg.port === 13306) mariaConnections.add(id)
      return {
        id, engine, name: cfg.name, address: `${cfg.host}:${cfg.port}`,
        version: engine === 'postgresql' ? 'PostgreSQL 17.12' : cfg.port === 13306 ? '11.4.12-MariaDB' : '8.4.11',
        database: cfg.database, tls: cfg.tls,
      }
    }
    const start = (result: any, slow = false) => {
      const id = `operation-${++next}`
      operations.set(id, {
        id,
        status: slow ? 'running' : 'succeeded',
        result: slow ? null : result,
        error: null,
      })
      return { id, error: null }
    }
    const recovery = () => JSON.parse(sessionStorage.getItem('mock-recovery') ?? '{"epoch":"","drafts":[]}')
    const saveRecovery = (state: any) => sessionStorage.setItem('mock-recovery', JSON.stringify(state))
    const loadSavedQueries = () => JSON.parse(sessionStorage.getItem('mock-saved-queries') ?? '[]')
    const storeSavedQueries = (queries: any[]) => {
      sessionStorage.setItem('mock-saved-queries', JSON.stringify(queries))
      return { queries, error: null }
    }
    const history = { enabled: true, notice: true, entries: [] as any[], error: null }
    const App = {
      PreviewCreateDatabase: async (request: any) => ({ sql: postgresConnections.has(request.connectionID)
        ? 'CREATE DATABASE "' + request.name.replaceAll('"', '""') + '"'
        : 'CREATE DATABASE `' + request.name.replaceAll('`', '``') + '`', error: null }),
      StartCreateDatabase: async (request: any) => {
        const state = window as any
        state.__databaseCreates = (state.__databaseCreates ?? 0) + 1
        state.__databaseRequest = request
        const reply = start(rows(0))
        if (request.confirmation !== request.name) throw new Error('Missing database confirmation')
        const outcome = state.__databaseOutcome
        if (outcome) {
          if (outcome === 'unknown') createdDatabases.add(request.name)
          operations.set(reply.id, { id: reply.id, status: 'failed', error: {
            code: outcome === 'unknown' ? 'database_create_unknown' : outcome,
            message: outcome === 'permission' ? 'Creating a PostgreSQL database requires CREATEDB or superuser rights.' : 'A database with this name already exists.',
            outcomeUnknown: outcome === 'unknown',
          } })
        } else createdDatabases.add(request.name)
        return reply
      },
      CheckDatabase: async (request: any) => {
        ;(window as any).__databaseChecks = ((window as any).__databaseChecks ?? 0) + 1
        return { exists: createdDatabases.has(request.name), error: null }
      },
      ListSavedQueries: async () => ({ queries: loadSavedQueries(), error: null }),
      SaveQuery: async ({ editorID, name, sql, mode }: any) => storeSavedQueries([
        ...loadSavedQueries(), { id: `saved-${++next}`, name, sql, mode, schema: editors.get(editorID) },
      ]),
      ListColumnTypes: async () => ({ types: [
        {value:'text',label:'text',group:'Common',argument:''},
        {value:'bigint',label:'bigint',group:'Numeric',argument:''},
        {value:'varchar',label:'varchar',group:'Character',argument:'length'},
      ], error: null }),
      GetTableStructure: async () => ({
        owner: 'fixture_owner',
        columns: [{ name: 'id', type: 'int', nullable: false, hasDefault: false }, { name: 'label', type: 'varchar(100)', nullable: true, hasDefault: false }],
        constraints: [{ name: 'PRIMARY', kind: 'PRIMARY KEY', columns: 'id' }],
        indexes: [{ name: 'PRIMARY', kind: 'Unique', columns: 'id' }], error: null,
      }),
      PreviewTableDesign: async (request: any) => ({ sql: `ALTER TABLE ${request.table} ADD COLUMN ${request.column.name} ${request.column.type}`, error: null }),
      StartTableDesign: async () => start(rows(0)),
      AccountClientHost: async () => ({ host: '192.168.65.1', error: null }),
      FindAccessPrincipals: async (_id: string, search: string) => (window as any).__directoryDenied
        ? { error: { code: 'permission', message: 'Catalog permission denied.' } }
        : { principals: [{ name: 'fixture_account', host: postgresConnections.has(_id) ? '' : '192.168.65.1', kind: 'login' }, { name: 'fixture_editors', host: postgresConnections.has(_id) || mariaConnections.has(_id) ? '' : '%', kind: postgresConnections.has(_id) || mariaConnections.has(_id) ? 'group' : 'account' }].filter(p => p.name.includes(search)), truncated: false, error: null },
      GetAccessMemberships: async () => ({ memberships: [{ name: 'fixture_editors', host: '', admin: false, inherit: true, setRole: true, default: false }], truncated: false, error: null }),
      CheckAccess: async (request: any) => {
        if ((window as any).__slowAccess) await new Promise(resolve => setTimeout(resolve, 600))
        return { allowed: false, granted: ['SELECT'], direct: !postgresConnections.has(request.connectionID), owner: postgresConnections.has(request.connectionID) ? 'fixture_owner' : '', ownerAccess: false, error: null }
      },
      PreviewAccess: async (request: any) => ({
        sql: request.action === 'create' ? `CREATE USER ${request.role} IDENTIFIED BY '[password entered]'` : request.action === 'create_role' ? `CREATE ROLE ${request.role}` : request.action.endsWith('_role') ? `${request.action} ${request.grantedRole} TO ${request.role}` :
          `GRANT ${request.privileges.join(', ')} ON ${request.schema}.* TO ${request.role}`, error: null,
      }),
      StartAccess: async (request: any) => {
        const state = window as any
        state.__accessRequests = [...(state.__accessRequests ?? []), request]
        const reply = start(rows(0))
        if (state.__accessUnknown) operations.set(reply.id, { id: reply.id, status: 'failed', error: { code: 'access_unknown', message: 'Outcome unknown.', outcomeUnknown: true } })
        return reply
      },
      ChooseCSVImport: async () => ({ token: 'csv-fixture', name: 'fixture.csv', cancelled: false, error: null }),
      PreviewCSVImport: async () => ({ headers: ['label'], sample: [{ line: 2, values: ['one'] }, { line: 3, values: [''] }], rowCount: 2, error: null }),
      StartCSVImport: async (request: any) => {
        if ((window as any).__csvFailure) {
          const unknown = (window as any).__csvFailure === 'unknown'
          const reply = start(null)
          operations.set(reply.id, { id: reply.id, status: 'failed', error: {
            code: unknown ? 'commit_unknown' : 'constraint', outcomeUnknown: unknown,
            message: unknown ? 'Commit could not be confirmed.' : 'CSV line 3 violates a unique constraint. No rows were imported.',
          } })
          return reply
        }
        ;(window as any).__csvImport = request
        return start({ ...rows(0), affectedRows: '2' })
      },
      ReleaseCSVSource: async () => { (window as any).__csvReleases = ((window as any).__csvReleases ?? 0) + 1 },
      PreviewTableDrop: async (request: any) => ({
        sql: `DROP TABLE \`${request.schema}\`.\`${request.table}\``, error: null,
      }),
      StartTableDrop: async (request: any) => {
        tableNames.splice(tableNames.indexOf(request.table), 1)
        return start(rows(0))
      },
      PreviewTableRename: async (request: any) => ({
        sql: `ALTER TABLE ${request.table} RENAME TO ${request.newName}`, error: null,
      }),
      StartTableRename: async (request: any) => {
        tableNames[tableNames.indexOf(request.table)] = request.newName
        return start(rows(0))
      },
      UpdateSavedQuerySQL: async (_id: string, id: string, _original: string, sql: string) =>
        storeSavedQueries(loadSavedQueries().map((query: any) => query.id === id ? { ...query, sql } : query)),
      RenameSavedQuery: async (_id: string, queryID: string, name: string) => storeSavedQueries(
        loadSavedQueries().map((query: any) => query.id === queryID ? { ...query, name } : query),
      ),
      DeleteSavedQuery: async (_id: string, queryID: string) => storeSavedQueries(
        loadSavedQueries().filter((query: any) => query.id !== queryID),
      ),
      ListHistory: async () => ({ ...history }),
      SetHistoryEnabled: async (_id: string, enabled: boolean) => {
        history.enabled = enabled
        history.notice = false
        return { ...history }
      },
      ClearHistory: async () => {
        history.entries = []
        return { ...history }
      },
      ListRecovery: async () => ({ ...recovery(), error: null }),
      SetRecoveryEnabled: async (enabled: boolean) => {
        const state = enabled ? { epoch: 'test-epoch', drafts: [] } : { epoch: '', drafts: [] }
        saveRecovery(state)
        return { ...state, error: null }
      },
      CheckpointSQL: async (_epoch: string, draft: any) => {
        if ((window as any).__failCheckpoint) return { error: { code: 'storage', message: 'Recovery checkpoint failed.' } }
        const state = recovery()
        state.drafts = state.drafts.filter((item: any) => item.id !== draft.id)
        if (draft.sql.trim()) state.drafts.push(draft)
        saveRecovery(state)
        return { error: null }
      },
      DeleteSQLDraft: async (_epoch: string, id: string) => {
        const state = recovery()
        state.drafts = state.drafts.filter((item: any) => item.id !== id)
        saveRecovery(state)
        return { error: null }
      },
      ListProfiles: async () => ({ profiles: [...profiles.values()], error: null }),
      SaveProfile: async (req: any) => {
        const id = req.id || `profile-${++next}`
        const profile = { id, connection: req.connection, passwordSaved: req.passwordMode === 'remember' }
        profiles.set(id, profile)
        return { profile, error: null }
      },
      DeleteProfile: async (id: string) => {
        profiles.delete(id)
        return { error: null }
      },
      ExportProfile: async (id: string) => {
        exported = profiles.get(id)?.connection
        return { cancelled: false, error: null }
      },
      ImportProfile: async () => {
        const id = `profile-${++next}`
        const profile = { id, connection: { ...exported, name: 'Imported connection' }, passwordSaved: false }
        profiles.set(id, profile)
        return { profile, error: null }
      },
      ConnectSaved: async (id: string) => ({ connection: connection(profiles.get(id).connection), error: null }),
      CancelApplicationClose: async (token: string) => {
        ;(window as any).__cancelledClose = token
      },
      ConfirmApplicationClose: async (token: string) => {
        if ((window as any).__failClose) return { error: { code: 'bridge', message: 'Close confirmation unavailable.' } }
        ;(window as any).__recoveryAtClose = recovery()
        ;(window as any).__confirmedClose = token
        return { error: null }
      },
      TestConnection: async (cfg: any) => ({ connection: connection(cfg), error: null }),
      Connect: async (cfg: any) =>
        cfg.password === 'bad'
          ? {
              connection: null,
              error: {
                code: 'authentication',
                message: 'Authentication failed.',
                sessionLost: false,
                outcomeUnknown: false,
              },
            }
          : { connection: connection(cfg), error: null },
      GetPreferences: async () => ({ preferences: JSON.parse(sessionStorage.getItem('mock-preferences') ?? '{"version":1,"sqlMode":"rows","pageSize":500}'), error: null }),
      SavePreferences: async (preferences: any) => {
        sessionStorage.setItem('mock-preferences', JSON.stringify(preferences))
        return { preferences, error: null }
      },
      Disconnect: async () => ({ error: null }),
      ListSchemas: async (id: string) => ({
        schemas: postgresConnections.has(id) ? ['public', 'Odd Schema'] : ['information_schema', 'querylight_test', ...createdDatabases],
        tables: [],
        error: null,
      }),
      ListTables: async () => ({
        schemas: [],
        tables: tableNames.map(
          (name) => ({ name, type: 'BASE TABLE' }),
        ),
        error: null,
      }),
      OpenEditor: async (_id: string, schema: string) => {
        if ((window as any).__delayEditor) {
          ;(window as any).__openingSchema = schema
          await new Promise<void>((resolve) => { (window as any).__finishEditor = resolve })
        }
        const id = `editor-${++next}`
        editors.set(id, schema)
        return { id, error: null }
      },
      CloseEditor: async (id: string) => {
        editors.delete(id)
        return { error: null }
      },
      PreviewCreateObject: async (request: any) => ({
        sql: request.table ? `CREATE TABLE ${request.schema}.${request.table}` : `CREATE SCHEMA "${request.schema}"`, error: null,
      }),
      StartCreateObject: async (request: any) => {
        if (request.table) tableNames.push(request.table)
        ;(window as any).__creation = request
        return start(rows(0))
      },
      StartTablePreview: async (request: any): Promise<{ id: string; error: null }> => {
        if (!postgresConnections.has(request.connectionID)) {
          const reply = await App.StartInspection(request.connectionID, request.schema, request.table)
          const operation = operations.get(reply.id)
          const result = operation.result
          const offset = request.offset ?? 0
          const size = request.pageSize || 500
          let matches = request.table === 'grid_rows' ? rows(650).rows : result.rows
          matches = matches.filter((row: any[]) => request.filters.every((filter: any) => {
            const cell = row[result.columns.findIndex((column: any) => column.name === filter.column)]
            if (filter.op === 'is_null') return cell.kind === 'null'
            if (filter.op === 'is_not_null') return cell.kind !== 'null'
            return cell.kind !== 'null' && (filter.op === 'equals' ? cell.value === filter.value :
              cell.value.toLowerCase().includes(filter.value.toLowerCase()))
          }))
          if (request.sortDirection === 'desc') matches = [...matches].reverse()
          result.rows = matches.slice(offset, offset + size)
          result.truncated = matches.length > offset + size
          result.nextOffset = result.truncated && result.table?.primaryKey.length ? offset + size : 0
          return reply
        }
        const editable = request.table === 'editable_samples'
        const result = rows(editable ? 2 : 650)
        if (editable) {
          result.columns.push(column('note', 'TEXT'))
          for (const row of result.rows) row.push(cell('', 'null'))
        }
        let previewRows = result.rows.filter((row) => request.filters.every((filter: any) => {
          const value = row[filter.column === 'id' ? 0 : 1].value
          return filter.op === 'equals' ? value === filter.value : value.toLowerCase().includes(filter.value.toLowerCase())
        }))
        if (request.sortDirection === 'desc') previewRows = previewRows.reverse()
        const offset = request.offset ?? 0
        const size = request.pageSize || 500
        return start({
          ...result, rows: previewRows.slice(offset, offset + size), truncated: previewRows.length > offset + size,
          nextOffset: previewRows.length > offset + size ? offset + size : 0,
          table: { engine: 'PostgreSQL', primaryKey: editable ? ['id'] : [],
            columns: editable ? [
              { name: 'id', dataType: 'int', nullable: false, generated: false, readOnly: true },
              { name: 'label', dataType: 'varchar', nullable: false, generated: false, insertable: true },
              { name: 'note', dataType: 'text', nullable: true, generated: false, insertable: true },
            ] : [],
            editCandidate: editable, insertCandidate: editable, deleteCandidate: editable, readOnlyReason: editable ? '' : 'No updatable PostgreSQL text or varchar columns.' },
        })
      },
      StartInspection: async (_id: string, _schema: string, table: string) => {
        ;(window as any).__inspections = ((window as any).__inspections ?? 0) + 1
        if (table === 'wide_table')
          return start({
            ...rows(1),
            columns: Array.from({ length: 100 }, (_, i) => column(`column_${i}`)),
            rows: [Array.from({ length: 100 }, (_, i) => cell(`value_${i}`))],
          })
        if (table === 'large_cells')
          return start({
            ...rows(1),
            rows: [[cell('1', 'integer'), { ...cell(''), unavailable: true, byteLength: 300000 }]],
          })
        if (table === 'value_samples')
          return start({
            ...rows(1),
            columns: [
              column('unsigned_bigint', 'UNSIGNED BIGINT'),
              column('exact_decimal', 'DECIMAL'),
            ],
            rows: [
              [
                cell('18446744073709551615', 'integer'),
                cell('12345678901234567890.1234500000', 'decimal'),
              ],
            ],
          })
        if (table === 'editable_samples') {
          const result = rows(2)
          return start({
            ...result,
            table: { engine: 'InnoDB', primaryKey: ['id'], editCandidate: true, insertCandidate: true, deleteCandidate: true,
              readOnlyReason: '', columns: [
                { name: 'id', dataType: 'int', nullable: false },
                { name: 'label', dataType: 'varchar', nullable: true, insertable: true },
              ] },
          })
        }
        return start({
          ...rows(table === 'empty_table' ? 0 : 500),
          table: { engine: 'InnoDB', primaryKey: ['id'], columns: [
            { name: 'id', dataType: 'int', nullable: false, generated: false },
            { name: 'label', dataType: 'varchar', nullable: true, generated: false },
          ], editCandidate: true,
            readOnlyReason: '' },
        })
      },
      StartApply: async (req: any) => {
        const state = window as any
        state.__applies = (state.__applies ?? 0) + 1
        if (state.__applyError) {
          const unknown = state.__applyError === 'unknown'
          const { id } = start(null)
          operations.set(id, { id, status: 'failed', error: {
            code: unknown ? 'commit_unknown' : 'conflict', outcomeUnknown: unknown, sessionLost: false,
            message: unknown ? 'Commit could not be confirmed.' : 'Preview row 1 was changed.',
          } })
          return { id, error: null }
        }
        state.__lastApply = req
        for (const change of req.changes) savedLabels.set(change.row, change.text)
        return start({ ...rows(0), affectedRows: String(req.changes.length + (req.inserts?.length ?? 0) + (req.deletes?.length ?? 0)) })
      },
      StartExecution: async (req: any) => {
        if (req.transaction) {
          const reply = start(rows(0))
          const state = req.transaction === 'begin' ? 'open' : 'idle'
          transactions.set(req.editorID, state)
          operations.get(reply.id).transactionState = state
          return reply
        }
        if (req.sql.includes('SYNTAX_ERROR')) {
          const reply = start(null)
          transactions.set(req.editorID, (window as any).__postgresSyntax ? 'failed' : transactions.get(req.editorID) ?? 'idle')
          operations.set(reply.id, { id: reply.id, status: 'failed', transactionState: transactions.get(req.editorID),
            error: { code: 'sql', message: 'SQL syntax error.', outcomeUnknown: false, sessionLost: false } })
          return reply
        }
        if (req.sql.includes('IMPLICIT_COMMIT')) {
          transactions.set(req.editorID, 'idle')
          const reply = start(rows(0))
          operations.get(reply.id).transactionState = 'idle'
          operations.get(reply.id).transactionNotice = 'The server implicitly committed the transaction.'
          return reply
        }
        if (req.recordHistory && history.enabled) {
          history.notice = false
          history.entries = [{
            id: `history-${++next}`, sql: req.sql, schema: editors.get(req.editorID),
            mode: req.mode, recordedAt: new Date().toISOString(),
          }, ...history.entries]
        }
        ;(window as any).__executions = ((window as any).__executions ?? 0) + 1
        if (req.sql.includes('DELAY_START'))
          await new Promise((resolve) => setTimeout(resolve, 500))
        return start(
          req.mode === 'statement'
            ? { ...rows(0), columns: [], affectedRows: '2', notice: 'Statement executed. No automatic retry.' }
            : req.sql.includes('NO_COLUMNS')
              ? { ...rows(0), columns: [], notice: 'No result columns. SQL has already run; it was not retried.' }
              : rows(2),
          req.sql.includes('SLEEP'),
        )
      },
      GetOperation: async (id: string) => operations.get(id),
      CancelOperation: async (id: string) => {
        operations.set(id, {
          id,
          status: 'cancelled',
          result: null,
          error: {
            code: 'cancelled',
            message: 'Operation cancelled. Editor session lost. A write may have executed.',
            sessionLost: true,
            outcomeUnknown: true,
          },
        })
        return { error: null }
      },
      ReleaseOperation: async (id: string) => {
        operations.delete(id)
        ;(window as any).__released = ((window as any).__released ?? 0) + 1
        return { error: null }
      },
    }
    ;(window as any).go = { main: { App } }
    ;(window as any).runtime = {
      EventsOnMultiple: (name: string, callback: (...args: any[]) => void) => {
        if (name === 'querylight:close-requested') (window as any).__requestClose = callback
        return () => { delete (window as any).__requestClose }
      },
      ClipboardSetText: async (value: string) => {
        if ((window as any).__clipboardFailure) return false
        ;(window as any).__copied = value
        return true
      },
    }
  })
}

async function connect(page: Page) {
  await page.getByRole('button', { name: 'MariaDB :13306' }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toBeVisible()
}

test.beforeEach(async ({ page }) => {
  await bridge(page)
  await page.goto('/')
})

test('connection manager layout', async ({ page }) => {
  await expect(page.getByRole('heading', { name: 'Make a connection' })).toBeVisible()
  await page.screenshot({ path: 'test-results/connection-manager.png', fullPage: true })
})

test('opt in to SQL recovery and restore text after restart without executing', async ({ page }) => {
  const toggle = page.getByRole('checkbox', { name: 'Recover unfinished SQL tabs' })
  await expect(toggle).toHaveCount(0)
  await connect(page)
  await page.getByRole('button', { name: 'SQL settings', exact: true }).click()
  await expect(toggle).not.toBeChecked()
  await toggle.click()
  await expect(toggle).toBeChecked()
  const editor = page.getByRole('textbox', { name: 'SQL statement' })
  const sql = "UPDATE grid_rows SET label = 'unfinished draft' WHERE id = 1;"
  await page.getByLabel('Run as').selectOption('statement')
  await editor.fill(sql)
  await expect(page.getByText('Recovery copy saved', { exact: true })).toBeVisible()

  await page.reload()
  const restore = page.getByRole('button', { name: 'Restore SQL' })
  await expect(restore).toBeDisabled()
  await connect(page)
  await page.getByRole('button', { name: 'Connections', exact: true }).click()
  await restore.click()
  await expect(editor).toHaveText(sql)
  await expect(page.getByLabel('Run as')).toHaveValue('statement')
  expect(await page.evaluate(() => (window as any).__executions ?? 0)).toBe(0)
  await page.getByRole('button', { name: 'Close SQL 2', exact: true }).click()
  await page.getByRole('button', { name: 'Discard and close', exact: true }).click()
  await expect(page.getByRole('tab', { name: 'SQL 2', exact: false })).toHaveCount(0)

  await page.getByRole('button', { name: 'Connections', exact: true }).click()
  await expect(restore).toHaveCount(0)
  await page.getByRole('button', { name: 'Back to workspace', exact: true }).click()
  await page.getByRole('button', { name: 'SQL settings', exact: true }).click()
  await toggle.click()
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(toggle).not.toBeChecked()
})

test('PostgreSQL uses a database-scoped workspace and read-only previews', async ({ page }) => {
  await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
  await expect(page.getByLabel('Database engine')).toHaveValue('postgresql')
  await expect(page.getByLabel('Database name', { exact: true })).toHaveValue('querylight_test')
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await expect(page.getByRole('combobox', { name: 'Schema', exact: true })).toHaveValue('public')
  await expect(page.locator('.context-bar')).toContainText('querylight_test')
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await expect(page.getByText('No updatable PostgreSQL text or varchar columns.')).toBeVisible()
  await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Edit local draft' })).toHaveCount(0)
  await page.getByRole('tab', { name: /SQL 1/ }).click()
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.getByText('2 rows fetched')).toBeVisible()
})

for (const fixture of ['PostgreSQL :15432', 'MariaDB :13306', 'MySQL :13307']) {
  test(`filters, sorts, and paginates previews on ${fixture}`, async ({ page }) => {
    await page.getByRole('button', { name: fixture, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
    const idHeader = page.getByRole('columnheader').filter({ has: page.getByRole('button', { name: /sort (on )?id/i }) })
    await page.getByRole('button', { name: 'Sort id ascending', exact: true }).click()
    await expect(idHeader).toHaveAttribute('aria-sort', 'ascending')
    await page.getByRole('button', { name: 'Sort id descending', exact: true }).click()
    await expect(idHeader).toHaveAttribute('aria-sort', 'descending')
    await expect(page.getByRole('gridcell', { name: 'Synthetic row 650', exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Clear sort on id', exact: true }).click()
    await expect(page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true })).toBeVisible()

    await page.getByRole('button', { name: 'Next', exact: true }).click()
    await expect(page.getByRole('gridcell', { name: 'Synthetic row 501', exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByLabel('Filter column').selectOption('id')
    await page.getByLabel('Filter match').selectOption('equals')
    await page.getByLabel('Filter value').fill('650')
    await page.getByRole('button', { name: 'Add filter', exact: true }).click()
    await expect(page.getByRole('gridcell', { name: 'Synthetic row 650', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Previous', exact: true })).toHaveCount(0)
    await page.getByRole('button', { name: 'Remove filter 1 on id' }).click()
    await expect(page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true })).toBeVisible()
  })
}

test('PostgreSQL drafts preserve the preview, survive conflict, and apply explicitly', async ({ page }) => {
  await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await page.getByRole('button', { name: '▦ editable_samples', exact: true }).click()
  await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
  await page.getByRole('button', { name: 'Edit local draft' }).click()
  await page.getByRole('textbox', { name: 'Draft value' }).fill('PostgreSQL draft')
  await page.getByRole('button', { name: 'Queue draft' }).click()
  await expect(page.getByRole('button', { name: 'Sort id ascending', exact: true })).toBeDisabled()
  expect(await page.evaluate(() => (window as any).__applies ?? 0)).toBe(0)

  await page.evaluate(() => { (window as any).__applyError = 'conflict' })
  await page.getByRole('button', { name: 'Apply Changes', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('Preview row 1 was changed.')
  await expect(page.locator('.draft-bar')).toContainText('1 changed cells')

  await page.evaluate(() => { (window as any).__applyError = '' })
  await page.keyboard.press('ControlOrMeta+s')
  await expect(page.getByText('Changes applied to 1 row.')).toBeVisible()
  await expect(page.getByRole('gridcell', { name: 'PostgreSQL draft', exact: true })).toBeVisible()
  await expect(page.locator('.draft-bar')).toHaveCount(0)
})

test('save, reopen, rename, and delete a named PostgreSQL query', async ({ page }) => {
  const connectPostgres = async () => {
    await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await expect(page.getByRole('tab', { name: /SQL 1/ })).toBeVisible()
  }
  await connectPostgres()
  const editor = page.getByRole('textbox', { name: 'SQL statement' })
  const sql = "SELECT 'latest migration';"
  await editor.fill(sql)
  await page.getByLabel('Run as').selectOption('statement')
  const button = page.getByRole('button', { name: 'Saved queries', exact: true })
  const dialog = page.getByRole('dialog', { name: 'Saved queries' })
  await button.click()
  await dialog.getByRole('textbox', { name: 'Save current SQL' }).fill('Check latest Ops Dashboard migration')
  await dialog.getByRole('button', { name: 'Save query', exact: true }).click()
  await expect(dialog.getByText('Check latest Ops Dashboard migration', { exact: true })).toBeVisible()

  await page.reload()
  await connectPostgres()
  await button.click()
  await dialog.getByRole('button', { name: 'Open SQL', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  await expect(editor).toHaveText(sql)
  await expect(page.getByLabel('Run as')).toHaveValue('statement')
  expect(await page.evaluate(() => (window as any).__executions ?? 0)).toBe(0)

  await button.click()
  await dialog.getByRole('button', { name: 'Rename', exact: true }).click()
  await dialog.getByRole('textbox', { name: 'New query name' }).fill('Check latest migration')
  await dialog.getByRole('button', { name: 'Save name', exact: true }).click()
  await expect(dialog.getByText('Check latest migration', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await page.getByRole('button', { name: 'Delete query', exact: true }).click()
  await expect(dialog.getByText('No saved queries for this connection.')).toBeVisible()
})

test('query history lives in the workspace and supports opening, opting out, and clearing', async ({ page }) => {
  const historyButton = page.getByRole('button', { name: 'History', exact: true })
  await expect(historyButton).toHaveCount(0)
  await connect(page)
  await expect(page.getByText('Query history saves submitted SQL', { exact: false })).toBeVisible()
  const editor = page.getByRole('textbox', { name: 'SQL statement' })
  const sql = "SELECT 'history smoke test';"
  await editor.fill(sql)
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.getByText('2 rows fetched')).toBeVisible()
  await historyButton.click()
  const panel = page.getByRole('dialog', { name: 'Query history' })
  await expect(panel.getByText(sql)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
  await expect(editor).toHaveText(sql)
  await historyButton.click()
  await panel.getByRole('button', { name: 'Open SQL' }).click()
  await expect(panel).toHaveCount(0)
  await expect(editor).toHaveText(sql)
  expect(await page.evaluate(() => (window as any).__executions ?? 0)).toBe(1)

  await historyButton.click()
  await panel.getByRole('checkbox', { name: 'Keep query history' }).click()
  await expect(panel.getByRole('checkbox', { name: 'Keep query history' })).not.toBeChecked()
  await panel.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(panel).toHaveCount(0)
  await editor.fill("SELECT 'do not record';")
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.getByText('2 rows fetched')).toBeVisible()
  await historyButton.click()
  await expect(panel.getByText('do not record', { exact: false })).toHaveCount(0)
  await panel.getByRole('button', { name: 'Clear history for this connection' }).click()
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(panel.getByText('No queries recorded for this connection.')).toBeVisible()
})

test('save a profile, export it, and import a password-free copy', async ({ page }) => {
  await page.getByRole('button', { name: 'MariaDB :13306' }).click()
  await page.getByRole('checkbox', { name: /Remember password/ }).check()
  await page.getByRole('button', { name: 'Save Connection', exact: true }).click()
  await expect(page.getByText('Connection saved.')).toBeVisible()
  const password = page.getByLabel('Password', { exact: true })
  await expect(password).toHaveValue('')
  await expect(password).toHaveAttribute('placeholder', 'Saved password')
  await page.getByRole('button', { name: 'Export…', exact: true }).click()
  await expect(page.getByText('Connection settings exported without a password.')).toBeVisible()
  await page.getByRole('button', { name: 'Import…', exact: true }).click()
  await expect(page.getByText('Connection imported.', { exact: false })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Connection name' })).toHaveValue('Imported connection')
  await expect(page.getByRole('checkbox', { name: /Remember password/ })).not.toBeChecked()
  await page.getByRole('button', { name: 'Delete Saved Connection', exact: true }).click()
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(page.getByText('Saved connection deleted.')).toBeVisible()
  await page.getByLabel('Saved connection').selectOption({ label: 'Local MariaDB' })
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toBeVisible()
})

test('styled application close defaults to keep working, handles Escape and confirms once', async ({ page }) => {
  await connect(page)
  const closeDialog = page.getByRole('dialog', { name: 'Close Querylight?', exact: true })
  await page.evaluate(() => (window as any).__requestClose('close-1'))
  await expect(closeDialog).toContainText('Close Querylight?')
  await expect(page.getByRole('button', { name: 'Keep working' })).toBeFocused()
  await page.screenshot({ path: 'test-results/close-confirmation.png', fullPage: true })
  await page.evaluate(() => (window as any).__requestClose('close-1'))
  await expect(closeDialog).toHaveCount(1)
  await page.keyboard.press('Escape')
  await expect(closeDialog).toHaveCount(0)
  expect(await page.evaluate(() => (window as any).__cancelledClose)).toBe('close-1')
  await expect(page.getByRole('textbox', { name: 'SQL statement' })).toContainText('value_samples')
  await page.evaluate(() => (window as any).__requestClose('close-2'))
  await page.getByRole('button', { name: 'Keep working' }).click()
  await expect(closeDialog).toHaveCount(0)
  await page.getByRole('button', { name: 'Close SQL 1', exact: true }).click()
  await page.evaluate(() => (window as any).__requestClose('close-over-tab-dialog'))
  await expect(closeDialog).toContainText('Close Querylight?')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'Close SQL 1?', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Keep working' }).click()
  await page.evaluate(() => { (window as any).__failClose = true; (window as any).__requestClose('close-3') })
  await page.getByRole('button', { name: 'Discard and close' }).click()
  await expect(closeDialog).toContainText('Close confirmation unavailable.')
  await expect(page.getByRole('button', { name: 'Keep working' })).toBeEnabled()
  await page.evaluate(() => { (window as any).__failClose = false })
  await page.getByRole('button', { name: 'Discard and close' }).click()
  await expect.poll(() => page.evaluate(() => (window as any).__confirmedClose)).toBe('close-3')
  await expect(page.getByRole('button', { name: 'Closing…' })).toBeDisabled()
})

test('application close flushes SQL recovery and remains open when checkpoint fails', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: 'SQL settings', exact: true }).click()
  await page.getByRole('checkbox', { name: 'Recover unfinished SQL tabs' }).check()
  await page.evaluate(() => { (window as any).__failCheckpoint = true })
  await page.getByRole('textbox', { name: 'SQL statement' }).fill("SELECT 'latest recovery text';")
  await page.evaluate(() => (window as any).__requestClose('close-with-recovery'))
  const dialog = page.getByRole('dialog', { name: 'Close Querylight?', exact: true })
  await expect(dialog).toContainText('saved for recovery')
  await dialog.getByRole('button', { name: 'Discard and close' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Recovery checkpoint failed.')
  expect(await page.evaluate(() => (window as any).__confirmedClose)).toBeUndefined()
  await page.evaluate(() => { (window as any).__failCheckpoint = false })
  await dialog.getByRole('button', { name: 'Discard and close' }).click()
  await expect.poll(() => page.evaluate(() => (window as any).__confirmedClose)).toBe('close-with-recovery')
  expect(await page.evaluate(() => (window as any).__recoveryAtClose.drafts[0].sql)).toBe("SELECT 'latest recovery text';")
})

test('local drafts retain changes across tabs, review and guard refresh without SQL execution', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
  await page.getByRole('button', { name: 'Edit local draft' }).click()
  await page.getByRole('textbox', { name: 'Draft value' }).fill('Draft only 雪\nsecond line')
  await page.getByRole('button', { name: 'Queue draft' }).click()
  await expect(page.locator('.draft-bar')).toContainText('1 pending rows · 1 changed cells')
  await expect(page.locator('.grid-cell.changed')).toHaveCount(1)
  await page.screenshot({ path: 'test-results/local-drafts.png', fullPage: true })
  await expect(page.getByRole('button', { name: 'Apply Changes', exact: true })).toBeEnabled()
  expect(await page.evaluate(() => (window as any).__applies ?? 0)).toBe(0)
  await page.getByRole('tab', { name: /SQL 1/ }).click()
  await page.getByRole('tab', { name: /grid_rows/ }).click()
  await expect(page.locator('.draft-bar')).toContainText('1 changed cells')
  await page.getByRole('button', { name: 'Review Changes' }).click()
  await expect(page.getByRole('dialog')).toContainText('Synthetic row 1')
  await expect(page.getByRole('dialog')).toContainText('Draft only 雪')
  await expect(page.getByRole('dialog')).toContainText('1 pending row · 1 changed cell')
  await page.getByRole('button', { name: 'Back to table' }).click()
  await page.getByRole('button', { name: '↻ Refresh', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('discards its local drafts')
  await page.getByRole('button', { name: 'Keep working' }).click()
  expect(await page.evaluate(() => (window as any).__inspections)).toBe(1)
  await page.getByRole('button', { name: 'Close grid_rows', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('local drafts')
  await page.getByRole('button', { name: 'Keep working' }).click()
  await page.getByRole('button', { name: 'Disconnect', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('local table drafts')
  await page.getByRole('button', { name: 'Keep working' }).click()
  await page.getByRole('button', { name: 'Discard Changes' }).click()
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect(page.locator('.draft-bar')).toHaveCount(0)
  await expect(page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true })).toBeVisible()
  expect(await page.evaluate(() => (window as any).__executions ?? 0)).toBe(0)
})

test('applies the active table by button and shortcut, preserving drafts on failures', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  const draft = async (original: string, value: string) => {
    await page.getByRole('gridcell', { name: original, exact: true }).click()
    await page.getByRole('button', { name: 'Edit local draft' }).click()
    await page.getByRole('textbox', { name: 'Draft value' }).fill(value)
    await page.getByRole('button', { name: 'Queue draft' }).click()
  }
  await draft('Synthetic row 1', 'Applied draft')
  await page.evaluate(() => (window as any).__requestClose('close-before-apply'))
  await page.keyboard.press('ControlOrMeta+s')
  expect(await page.evaluate(() => (window as any).__applies ?? 0)).toBe(0)
  await page.getByRole('dialog', { name: 'Close Querylight?', exact: true }).getByRole('button', { name: 'Keep working' }).click()
  const apply = page.getByRole('button', { name: 'Apply Changes', exact: true })
  await page.getByRole('tab', { name: /SQL 1/ }).click()
  await page.keyboard.press('Control+s')
  expect(await page.evaluate(() => (window as any).__applies ?? 0)).toBe(0)
  await page.getByRole('tab', { name: /grid_rows/ }).click()
  await page.evaluate(() => { (window as any).__applyError = 'conflict' })
  await apply.click()
  await expect(page.getByRole('alert')).toContainText('Preview row 1 was changed.')
  await expect(page.locator('.draft-bar')).toContainText('1 changed cells')
  await page.evaluate(() => { (window as any).__applyError = '' })
  await page.keyboard.press('ControlOrMeta+s')
  await expect(page.getByText('Changes applied to 1 row.')).toBeVisible()
  await expect(page.locator('.draft-bar')).toHaveCount(0)
  await draft('Applied draft', 'Unconfirmed draft')
  await page.evaluate(() => { (window as any).__applyError = 'unknown' })
  await apply.click()
  await expect(page.getByRole('alert')).toContainText('Commit could not be confirmed.')
  await expect(apply).toBeDisabled()
  await expect(page.locator('.draft-bar')).toContainText('1 changed cells')
  await page.keyboard.press('Meta+s')
  expect(await page.evaluate(() => (window as any).__applies)).toBe(3)
})

test('opening SQL retains the requested database when explorer selection changes', async ({ page }) => {
  await connect(page)
  await page.evaluate(() => { (window as any).__delayEditor = true })
  await page.getByRole('button', { name: 'New SQL editor', exact: true }).click()
  await expect.poll(() => page.evaluate(() => (window as any).__openingSchema)).toBe('querylight_test')
  await page.getByRole('combobox', { name: 'Database', exact: true }).selectOption('information_schema')
  await page.evaluate(() => (window as any).__finishEditor())
  await expect(page.getByRole('tab', { name: /SQL 2/ })).toHaveAttribute('title', 'querylight_test · SQL 2')
  await expect(page.getByRole('textbox', { name: 'SQL statement' })).toContainText('value_samples')
  await expect(page.getByRole('combobox', { name: 'Database', exact: true })).toHaveValue('information_schema')
})

test('zero-column results retain execution feedback without implying a retry', async ({ page }) => {
  await connect(page)
  await page.getByRole('textbox', { name: 'SQL statement' }).fill('DO 1 /* NO_COLUMNS */')
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.locator('.result-notice')).toContainText('SQL has already run; it was not retried.')
  await page.getByLabel('Run as').selectOption('statement')
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.locator('.result-notice')).toHaveText('Statement executed. No automatic retry.')
})

test('connection feedback, SQL execution and cancellation preserve text', async ({ page }) => {
  await page.getByRole('button', { name: 'MariaDB :13306' }).click()
  await page.getByRole('textbox', { name: 'Password', exact: true }).fill('bad')
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('Authentication failed')
  await connect(page)
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.getByRole('grid')).toBeVisible()
  await expect(page.getByText('2 rows fetched')).toBeVisible()
  const editor = page.getByRole('textbox', { name: 'SQL statement' })
  await editor.fill('SELECT SLEEP(15);')
  await editor.press('ControlOrMeta+Enter')
  await expect(page.getByRole('button', { name: 'Cancel', exact: true })).toBeEnabled()
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('A write may have executed')
  await expect(editor).toHaveText('SELECT SLEEP(15);')
  await expect(page.getByRole('button', { name: /▶ Run/ })).toBeDisabled()
  await page.getByRole('button', { name: 'New SQL session', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 2/ })).toBeVisible()
})

test('virtualizes rows and columns and inspects exact values', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await expect(page.getByRole('grid')).toBeVisible()
  await expect(page.getByText('Result limit reached')).toBeVisible()
  await expect(page.locator('.table-toolbar')).toContainText('Queue text changes')
  await expect(page.getByText('TEXT DRAFTS', { exact: true })).toBeVisible()
  expect(await page.getByRole('gridcell').count()).toBeLessThan(100)
  await page.locator('.grid-scroll').evaluate((el) => {
    el.scrollTop = el.scrollHeight
  })
  await expect(page.getByRole('gridcell', { name: 'Synthetic row 500', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '▦ wide_table', exact: true }).click()
  expect(await page.getByRole('columnheader').count()).toBeLessThan(15)
  await page.locator('.grid-scroll').evaluate((el) => {
    el.scrollLeft = el.scrollWidth
  })
  await expect(page.getByRole('gridcell', { name: 'value_99', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '▦ value_samples', exact: true }).click()
  await page.getByRole('gridcell', { name: '18446744073709551615', exact: true }).click()
  await expect(page.locator('.value-inspector pre')).toHaveText('18446744073709551615')
  await page.getByRole('gridcell', { name: '12345678901234567890.1234500000', exact: true }).click()
  await expect(page.locator('.value-inspector pre')).toHaveText('12345678901234567890.1234500000')
  await page.getByRole('button', { name: 'Copy value', exact: true }).click()
  await expect(page.locator('.value-inspector')).toContainText('Copied')
  expect(await page.evaluate(() => (window as any).__copied)).toBe(
    '12345678901234567890.1234500000',
  )
  await page.screenshot({ path: 'test-results/workspace.png', fullPage: true })
})

test('empty and oversized results and guarded tab closing', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ empty_table', exact: true }).click()
  await expect(page.getByText('No rows returned.')).toBeVisible()
  await page.getByRole('button', { name: '▦ large_cells', exact: true }).click()
  await page.getByRole('gridcell', { name: /Unavailable/ }).click()
  await expect(page.getByRole('button', { name: 'Copy value' })).toBeDisabled()
  await page.getByRole('button', { name: 'Close SQL 1', exact: true }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.getByRole('button', { name: 'Keep working', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toBeVisible()
  await page.getByRole('button', { name: 'Close SQL 1', exact: true }).click()
  await page.getByRole('button', { name: 'Close tab', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toHaveCount(0)
})

test('connection workspaces retain independent tabs and statement mode reports writes', async ({
  page,
}) => {
  await connect(page)
  await page.getByLabel('Run as').selectOption('statement')
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.getByText('2 rows affected', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Connections', exact: true }).click()
  await page.getByRole('button', { name: 'MySQL :13307' }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 2/ })).toBeVisible()
  await page.getByLabel('Active connection').selectOption({ label: 'Local MariaDB' })
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toBeVisible()
  await expect(page.getByText('2 rows affected', { exact: true })).toBeVisible()
})

test('closing a tab before operation registration cannot overwrite another result', async ({
  page,
}) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ empty_table', exact: true }).click()
  await expect(page.getByText('No rows returned.')).toBeVisible()
  await page.getByRole('tab', { name: /SQL 1/ }).click()
  await page.getByRole('textbox', { name: 'SQL statement' }).fill('SELECT 1 /* DELAY_START */')
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await page.getByRole('button', { name: 'Close SQL 1', exact: true }).click()
  await page.getByRole('button', { name: 'Discard and close', exact: true }).click()
  await expect(page.getByText('No rows returned.')).toBeVisible()
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => (window as any).__released ?? 0)).toBeGreaterThan(0)
  await expect(page.getByText('No rows returned.')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
})


test('reviews and applies mixed PostgreSQL row drafts', async ({ page }) => {
  await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await page.getByRole('button', { name: '▦ editable_samples', exact: true }).click()
  for (const mode of ['default', 'null', 'value']) {
    await page.getByRole('button', { name: 'Add row', exact: true }).click()
    await page.getByRole('dialog', { name: 'Add row' }).getByRole('group', { name: /^note/ }).getByLabel('Use').selectOption(mode)
    await page.getByRole('button', { name: 'Queue row', exact: true }).click()
  }
  await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
  await page.getByRole('button', { name: 'Queue row deletion', exact: true }).click()
  await page.getByRole('button', { name: 'Review Changes', exact: true }).click()
  const review = page.getByRole('dialog', { name: 'Review local drafts' })
  await expect(review).toContainText('4 pending rows')
  await expect(review).toContainText('NULL')
  await expect(review).toContainText('(empty text)')
  await expect(review).toContainText('Delete preview row 1')
  await page.getByRole('button', { name: 'Back to table', exact: true }).click()
  await page.getByRole('button', { name: 'Apply Changes', exact: true }).click()
  await expect(page.getByText('Changes applied to 4 rows.')).toBeVisible()
  const sent = await page.evaluate(() => (window as any).__lastApply)
  expect(sent.deletes).toEqual([0])
  expect(sent.inserts.map((row: any) => row.values)).toEqual([
    [], [{ column: 'note', mode: 'null', text: '' }], [{ column: 'note', mode: 'value', text: '' }],
  ])
})

test('reviews creation, controls transactions, and changes PostgreSQL pages', async ({ page }) => {
  await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await page.getByRole('button', { name: 'New schema', exact: true }).click()
  const create = page.getByRole('dialog', { name: 'Create schema' })
  await create.getByLabel('Schema name').fill('Team Reports')
  await create.getByRole('button', { name: 'Review SQL', exact: true }).click()
  await expect(create).toContainText('CREATE SCHEMA "Team Reports"')
  expect(await page.evaluate(() => (window as any).__creation)).toBeUndefined()
  await create.getByRole('button', { name: 'Create schema', exact: true }).click()
  await expect(create).toHaveCount(0)
  await page.getByRole('button', { name: 'Begin', exact: true }).click()
  await expect(page.getByText('Transaction open', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Commit', exact: true }).click()
  await page.getByRole('dialog', { name: 'Commit transaction?' }).getByRole('button', { name: 'Commit transaction', exact: true }).click()
  await expect(page.getByText('No open transaction', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(page.getByRole('gridcell', { name: 'Synthetic row 501', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Previous', exact: true }).click()
  await expect(page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true })).toBeVisible()
})


test('renames a table and explicitly updates matching saved SQL', async ({ page }) => {
  await connect(page)
  await page.evaluate(() => sessionStorage.setItem('mock-saved-queries', JSON.stringify([
    { id: 'match', name: 'Grid lookup', schema: 'querylight_test', mode: 'rows', sql: 'SELECT * FROM grid_rows' },
    { id: 'other', name: 'Other query', schema: 'querylight_test', mode: 'rows', sql: 'SELECT 1' },
  ])))
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('button', { name: 'Structure', exact: true }).click()
  await page.getByRole('button', { name: 'Rename table', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('New name').fill('renamed_grid')
  await dialog.getByRole('button', { name: 'Review SQL' }).click()
  await expect(dialog).toContainText('ALTER TABLE grid_rows RENAME TO renamed_grid')
  await dialog.getByRole('button', { name: 'Rename table', exact: true }).click()
  await expect(dialog.getByRole('heading')).toHaveText('Review saved queries')
  await expect(dialog.getByText('Other query')).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Grid lookup · querylight_test' }).click()
  await dialog.getByRole('textbox', { name: 'Grid lookup' }).fill('SELECT * FROM renamed_grid')
  await dialog.getByRole('button', { name: 'Save SQL', exact: true }).click()
  await expect(dialog.getByRole('status')).toHaveText('Saved changes to Grid lookup.')
  await dialog.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByRole('tab', { name: /renamed_grid/ })).toBeVisible()
  await expect(page.getByRole('button', { name: '▦ renamed_grid', exact: true })).toBeVisible()
})

test('reviews a table drop and requires the exact name before submitting', async ({ page }) => {
  await connect(page)
  await page.evaluate(() => sessionStorage.setItem('mock-saved-queries', JSON.stringify([
    { id: 'match', name: 'Fixture lookup', schema: 'querylight_test', mode: 'rows', sql: 'SELECT * FROM empty_table' },
  ])))
  await page.getByRole('button', { name: '▦ empty_table', exact: true }).click()
  await page.getByRole('button', { name: 'Structure', exact: true }).click()
  await page.getByRole('button', { name: 'Delete table', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Delete table' })
  await expect(dialog).toContainText('DROP TABLE `querylight_test`.`empty_table`')
  await expect(dialog).toContainText('Fixture lookup')
  const confirm = dialog.getByRole('button', { name: 'Delete table', exact: true })
  await expect(confirm).toBeDisabled()
  await dialog.getByLabel('Type the table name to confirm').fill('EMPTY_TABLE')
  await expect(confirm).toBeDisabled()
  await dialog.getByLabel('Type the table name to confirm').fill('empty_table')
  await confirm.click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('tab', { name: /empty_table/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '▦ empty_table', exact: true })).toHaveCount(0)
  expect(await page.evaluate(() => JSON.parse(sessionStorage.getItem('mock-saved-queries')!))).toHaveLength(1)
})

for (const fixture of ['MariaDB :13306', 'MySQL :13307']) {
  test(`creates a table from the explorer on ${fixture}`, async ({ page }) => {
    await page.getByRole('button', { name: fixture, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: 'New table', exact: true }).click()
    const create = page.getByRole('dialog', { name: 'Create table' })
    await create.getByLabel('Table name').fill('creation_smoke')
    await create.getByLabel('Name', { exact: true }).fill('id')
    await create.getByRole('combobox', { name: 'Type', exact: true }).selectOption('bigint')
    await create.getByLabel('Primary key').check()
    await create.getByRole('combobox', { name: 'Default', exact: true }).selectOption('identity')
    await create.getByRole('button', { name: 'Review SQL' }).click()
    await expect(create).toContainText('CREATE TABLE querylight_test.creation_smoke')
    await create.getByRole('button', { name: 'Create table', exact: true }).click()
    await expect(page.getByRole('button', { name: '▦ creation_smoke', exact: true })).toBeVisible()
  })
}

for (const fixture of ['MariaDB :13306', 'MySQL :13307']) {
  test(`queues and applies inserts and deletions on ${fixture}`, async ({ page }) => {
    await page.getByRole('button', { name: fixture, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: '▦ editable_samples', exact: true }).click()
    await page.getByRole('button', { name: 'Add row', exact: true }).click()
    const insert = page.getByRole('dialog', { name: 'Add row' })
    await insert.getByRole('combobox', { name: 'Use' }).selectOption('value')
    await insert.getByRole('button', { name: 'Queue row' }).click()
    await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
    await page.getByRole('button', { name: 'Queue row deletion' }).click()
    await page.getByRole('button', { name: 'Review Changes' }).click()
    const review = page.getByRole('dialog', { name: 'Review local drafts' })
    await expect(review).toContainText('(empty text)')
    await expect(review).toContainText('Delete preview row 1')
    await review.getByRole('button', { name: 'Back to table' }).click()
    await page.getByRole('button', { name: 'Apply Changes' }).click()
    await expect(page.getByText('Changes applied to 2 rows.')).toBeVisible()
  })
}

test('manages an editor transaction, reviews a column change and redacts account passwords', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: 'Begin', exact: true }).click()
  await expect(page.getByText('Transaction open', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Rollback', exact: true }).click()
  await expect(page.getByText('No open transaction', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('button', { name: 'Structure', exact: true }).click()
  await page.getByRole('button', { name: 'Add column', exact: true }).click()
  const table = page.getByRole('dialog', { name: 'Add column' })
  await table.getByLabel('New column name').fill('notes')
  await table.getByRole('combobox', { name: 'Type', exact: true }).selectOption('varchar')
  await table.getByLabel('Length', { exact: true }).fill('80')
  await table.getByRole('button', { name: 'Review SQL' }).click()
  await expect(table).toContainText('ALTER TABLE grid_rows ADD COLUMN notes varchar(80)')
  await table.getByRole('button', { name: 'Apply change' }).click()
  await expect(table).toHaveCount(0)
  await expect(page.getByRole('table', { name: 'Keys and constraints' })).toContainText('PRIMARY KEY')
  await page.getByRole('button', { name: 'Data', exact: true }).click()
  await expect(page.getByRole('grid')).toBeVisible()
  await page.getByRole('button', { name: 'Permissions', exact: true }).click()
  const access = page.getByRole('dialog', { name: 'Permissions and accounts' })
  await expect(access.getByRole('textbox', { name: /Account host/ })).toHaveValue('192.168.65.1')
  await access.getByLabel('Account name').fill('fixture_account')
  await access.getByRole('button', { name: 'Check current access' }).click()
  await expect(access.getByText('Direct grant found', { exact: true })).toBeVisible()
  await expect(access.getByRole('button', { name: 'Review SQL' })).toBeDisabled()
  await access.getByRole('checkbox', { name: /^SELECT/ }).check()
  await access.getByRole('checkbox', { name: /^INSERT/ }).check()
  await access.getByRole('button', { name: 'Review SQL' }).click()
  await expect(access).toContainText('GRANT SELECT, INSERT ON querylight_test.* TO fixture_account')
  await access.getByRole('button', { name: 'Back', exact: true }).click()
  await access.getByRole('button', { name: 'Create account', exact: true }).click()
  await access.getByLabel('Password').fill('fixture-secret')
  await access.getByRole('button', { name: 'Review SQL' }).click()
  await expect(access).toContainText('[password entered]')
  await expect(access).not.toContainText('fixture-secret')
  await access.getByRole('button', { name: 'Apply change' }).click()
  await expect(access.getByRole('status')).toContainText('Change applied')
  await expect(access.getByLabel('Password')).toHaveValue('')
  await access.getByRole('button', { name: 'Cancel', exact: true }).click()
})

for (const preset of ['PostgreSQL :15432', 'MariaDB :13306', 'MySQL :13307']) {
  test(`permissions workflow creates and assigns a group role on ${preset}`, async ({ page }) => {
    const pg = preset.startsWith('PostgreSQL')
    const maria = preset.startsWith('MariaDB')
    await page.getByRole('button', { name: preset, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: 'Permissions', exact: true }).click()
    const access = page.getByRole('dialog', { name: 'Permissions and accounts' })
    if (pg) {
      await page.setViewportSize({ width: 800, height: 640 })
      await expect(access.getByRole('heading', { name: 'Permissions and accounts' })).toBeVisible()
      await expect(access.getByRole('button', { name: 'Review SQL', exact: true })).toBeInViewport()
      await page.screenshot({ path: 'test-results/permissions-compact.png', fullPage: true })
      await page.setViewportSize({ width: 1280, height: 820 })
    }
    await access.getByRole('button', { name: 'Create account', exact: true }).click()
    await access.getByRole('combobox', { name: 'Action', exact: true }).selectOption('create_role')
    await access.getByLabel(pg ? 'Role name' : 'Account name', { exact: true }).fill('fixture_editors')
    if (!pg && !maria) await access.getByLabel('Account host', { exact: true }).fill('%')
    await expect(access.getByLabel('Password', { exact: true })).toHaveCount(0)
    if (maria) await expect(access.getByLabel('Account host', { exact: true })).toHaveCount(0)
    await access.getByRole('button', { name: 'Review SQL', exact: true }).click()
    expect(await page.evaluate(() => (window as any).__accessRequests ?? [])).toEqual([])
    await expect(access.locator('pre')).toContainText('CREATE ROLE fixture_editors')
    await access.getByRole('button', { name: 'Apply change', exact: true }).click()
    await expect(access.getByRole('status')).toContainText('Change applied')
    await access.getByRole('button', { name: 'Role membership', exact: true }).click()
    await access.getByText('Find an existing account or role', { exact: true }).click()
    await access.getByRole('button', { name: /^fixture_account/ }).click()
    if (maria) await expect(access.getByRole('combobox', { name: 'Identity type', exact: true })).toHaveValue('login')
    await access.getByRole('button', { name: 'Check memberships', exact: true }).click()
    await expect(access.locator('.memberships')).toContainText('fixture_editors')
    await expect(access.locator('.memberships')).toContainText(pg ? 'Inherit: yes' : 'Not a default role')
    if (pg) await page.screenshot({ path: 'test-results/permissions-membership.png', fullPage: true })
    await access.getByLabel('Group role to assign or remove').fill('fixture_editors')
    if (!pg && !maria) await access.getByLabel('Group role host').fill('%')
    await access.getByRole('button', { name: 'Review SQL', exact: true }).click()
    await expect(access.locator('pre')).toContainText('grant_role fixture_editors TO fixture_account')
    await access.getByRole('button', { name: 'Apply change', exact: true }).click()
    await expect(access.getByRole('status')).toContainText('Change applied')
    const requests = await page.evaluate(() => (window as any).__accessRequests)
    expect(requests).toHaveLength(2)
    expect(requests[0].action).toBe('create_role')
    expect(requests[0].roleKind).toBe('group')
    expect(requests[1].action).toBe('grant_role')
    expect(requests[1].role).toBe('fixture_account')
    if (!pg) {
      await access.getByRole('combobox', { name: 'Action', exact: true }).selectOption('default_role')
      await access.getByRole('button', { name: 'Review SQL', exact: true }).click()
      await expect(access).toContainText('replaces the account')
      await access.getByRole('button', { name: 'Apply change', exact: true }).click()
      await expect(access.getByRole('status')).toContainText('Change applied')
      expect(await page.evaluate(() => (window as any).__accessRequests[2].action)).toBe('default_role')
    }
  })
}

test('permissions workflow explains PostgreSQL ownership and rejects stale access checks', async ({ page }) => {
  await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('button', { name: 'Structure', exact: true }).click()
  await expect(page.getByText('Owner:', { exact: false })).toContainText('fixture_owner')
  await page.getByRole('button', { name: 'Permissions', exact: true }).click()
  const access = page.getByRole('dialog', { name: 'Permissions and accounts' })
  await access.getByLabel('Role name', { exact: true }).fill('fixture_account')
  await access.getByRole('combobox', { name: 'Scope', exact: true }).selectOption('table')
  await access.getByLabel('Object name', { exact: true }).fill('grid_rows')
  await access.getByRole('button', { name: 'Check current access', exact: true }).click()
  await expect(access.locator('.owner-details')).toContainText('fixture_owner')
  await expect(access.locator('.owner-details')).toContainText('do not allow table renaming')
  await access.getByRole('checkbox', { name: /^SELECT/ }).check()
  await page.screenshot({ path: 'test-results/permissions-postgres-access.png', fullPage: true })
  await page.evaluate(() => { (window as any).__slowAccess = true })
  await access.getByRole('button', { name: 'Check current access', exact: true }).click()
  await access.getByLabel('Role name', { exact: true }).fill('different_role')
  await expect(access.getByRole('checkbox', { name: /^SELECT/ })).not.toBeChecked()
  await expect(access.getByRole('button', { name: 'Review SQL', exact: true })).toBeDisabled()
  await expect(access.getByRole('button', { name: 'Check current access', exact: true })).toBeEnabled()
  await expect(access.locator('.owner-details')).toHaveCount(0)
})

test('permissions workflow keeps manual entry usable without directory access and blocks uncertain replay', async ({ page }) => {
  await page.evaluate(() => { (window as any).__directoryDenied = true })
  await connect(page)
  await page.getByRole('button', { name: 'Permissions', exact: true }).click()
  const access = page.getByRole('dialog', { name: 'Permissions and accounts' })
  await access.getByText('Find an existing account or role', { exact: true }).click()
  await expect(access.getByRole('alert')).toContainText('exact identity')
  await access.getByLabel('Account name', { exact: true }).fill('manual_account')
  await access.getByRole('checkbox', { name: /^SELECT/ }).check()
  await access.getByRole('button', { name: 'Review SQL', exact: true }).click()
  await page.evaluate(() => { (window as any).__accessUnknown = true })
  await access.getByRole('button', { name: 'Apply change', exact: true }).click()
  await expect(access.getByRole('alert')).toContainText('could not be confirmed')
  await expect(access.getByRole('button', { name: 'Apply change', exact: true })).toBeDisabled()
  await expect(access.getByRole('button', { name: 'Back', exact: true })).toBeDisabled()
  expect(await page.evaluate(() => (window as any).__accessRequests.length)).toBe(1)
})

test('previews, maps and explicitly imports a CSV file', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ editable_samples', exact: true }).click()
  await page.getByRole('button', { name: 'Import CSV', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Import CSV' })
  await dialog.getByRole('button', { name: 'Choose CSV' }).click()
  await expect(dialog.getByRole('table', { name: 'CSV preview' })).toContainText('one')
  await expect(dialog.getByRole('combobox', { name: 'Map CSV column 1' })).toHaveValue('label')
  await dialog.getByRole('combobox', { name: 'Empty field rule for CSV column 1' }).selectOption('null')
  await page.evaluate(() => (window as any).__requestClose('close-over-csv'))
  await page.getByRole('dialog', { name: 'Close Querylight?', exact: true }).getByRole('button', { name: 'Keep working' }).click()
  await expect(dialog.getByRole('combobox', { name: 'Empty field rule for CSV column 1' })).toHaveValue('null')
  expect(await page.evaluate(() => (window as any).__csvReleases ?? 0)).toBe(0)
  await dialog.getByRole('button', { name: 'Review import' }).click()
  await expect(dialog.getByRole('heading', { name: 'Insert 2 rows' })).toBeVisible()
  expect(await page.evaluate(() => (window as any).__csvImport)).toBeUndefined()
  await dialog.getByRole('button', { name: 'Import rows' }).click()
  await expect(page.getByText('Imported 2 rows.')).toBeVisible()
  expect(await page.evaluate(() => (window as any).__csvImport.mappings)).toEqual([
    { source: 0, column: 'label', empty: 'null' },
  ])
})

test('SQL defaults survive reload and apply only to newly opened tabs and pages', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: 'SQL settings', exact: true }).click()
  await page.getByLabel('Default run mode').selectOption('statement')
  await page.getByLabel('Rows per new table preview page').selectOption('100')
  await expect(page.getByLabel('Run as')).toHaveValue('rows')
  await page.getByRole('button', { name: 'New SQL editor', exact: true }).click()
  await expect(page.getByLabel('Run as')).toHaveValue('statement')
  await page.reload()
  await connect(page)
  await expect(page.getByLabel('Run as')).toHaveValue('statement')
  await page.getByRole('button', { name: 'SQL settings', exact: true }).click()
  await expect(page.getByLabel('Rows per new table preview page')).toHaveValue('100')
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await expect(page.getByText('100 rows fetched', { exact: false })).toBeVisible()
  expect(await page.evaluate(() => (window as any).__executions ?? 0)).toBe(0)
})

for (const preset of ['PostgreSQL :15432', 'MariaDB :13306', 'MySQL :13307']) {
  test(`transaction controls recover from SQL errors on ${preset}`, async ({ page }) => {
    await page.getByRole('button', { name: preset, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: 'Begin', exact: true }).click()
    await expect(page.getByText('Transaction open', { exact: true })).toBeVisible()
    await page.evaluate((postgres) => { (window as any).__postgresSyntax = postgres }, preset.startsWith('PostgreSQL'))
    await page.getByLabel('Run as').selectOption('statement')
    const editor = page.getByRole('textbox', { name: 'SQL statement' })
    await editor.fill('SELEC /* SYNTAX_ERROR */')
    await page.getByRole('button', { name: /▶ Run/ }).click()
    await expect(page.getByRole('alert')).toContainText('SQL syntax error')
    await expect(editor).toContainText('SYNTAX_ERROR')
    if (preset.startsWith('PostgreSQL')) {
      await expect(page.getByRole('button', { name: 'Commit', exact: true })).toBeDisabled()
      await expect(page.getByText('Transaction failed · Rollback required')).toBeVisible()
    }
    await page.getByRole('button', { name: 'Rollback', exact: true }).click()
    await expect(page.getByText('No open transaction', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Begin', exact: true }).click()
    await page.getByRole('button', { name: 'Commit', exact: true }).click()
    await page.getByRole('button', { name: 'Commit transaction', exact: true }).click()
    await expect(page.getByText('No open transaction', { exact: true })).toBeVisible()
    if (!preset.startsWith('PostgreSQL')) {
      await page.getByRole('button', { name: 'Begin', exact: true }).click()
      await editor.fill('CREATE TABLE fixture /* IMPLICIT_COMMIT */')
      await page.getByRole('button', { name: /▶ Run/ }).click()
      await expect(page.getByText('The server implicitly committed the transaction.')).toBeVisible()
      await expect(page.getByRole('button', { name: 'Rollback', exact: true })).toBeDisabled()
    }
  })

  test(`CSV failures retain review and uncertain outcomes block retry on ${preset}`, async ({ page }) => {
    await page.getByRole('button', { name: preset, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: '▦ editable_samples', exact: true }).click()
    const openReview = async () => {
      await page.getByRole('button', { name: 'Import CSV', exact: true }).click()
      const dialog = page.getByRole('dialog', { name: 'Import CSV', exact: true })
      await dialog.getByRole('button', { name: 'Choose CSV' }).click()
      await dialog.getByRole('button', { name: 'Review import' }).click()
      return dialog
    }
    let dialog = await openReview()
    await page.evaluate(() => { (window as any).__csvFailure = 'constraint' })
    await dialog.getByRole('button', { name: 'Import rows' }).click()
    await expect(dialog).toContainText('CSV line 3')
    await expect(dialog.getByRole('button', { name: 'Import rows' })).toBeEnabled()
    await page.evaluate(() => { (window as any).__csvFailure = '' })
    await dialog.getByRole('button', { name: 'Import rows' }).click()
    await expect(page.getByText('Imported 2 rows.')).toBeVisible()
    dialog = await openReview()
    await page.evaluate(() => { (window as any).__csvFailure = 'unknown' })
    await dialog.getByRole('button', { name: 'Import rows' }).click()
    await expect(dialog).toContainText('Check the table before trying again')
    await expect(dialog.getByRole('button', { name: 'Import rows' })).toBeDisabled()
  })
}

test('clipboard preserves multiline draft text and reports a native clipboard failure', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
  await page.getByRole('button', { name: 'Edit local draft' }).click()
  const text = 'first line 雪\nsecond line 🎮'
  await page.getByRole('textbox', { name: 'Draft value' }).fill(text)
  await page.getByRole('button', { name: 'Queue draft' }).click()
  await page.getByRole('button', { name: 'Copy value', exact: true }).click()
  expect(await page.evaluate(() => (window as any).__copied)).toBe(text)
  await page.evaluate(() => { (window as any).__clipboardFailure = true })
  await page.getByRole('button', { name: 'Copy value', exact: true }).click()
  await expect(page.locator('.value-inspector')).toContainText('Select and copy the value below.')
  await expect(page.locator('.value-inspector pre')).toHaveText(text)
})

test('disconnect during a slow query settles the workspace without replay on reconnect', async ({ page }) => {
  await connect(page)
  await page.getByRole('textbox', { name: 'SQL statement' }).fill('SELECT SLEEP(15)')
  await page.getByRole('button', { name: /▶ Run/ }).click()
  await expect(page.getByRole('button', { name: 'Cancel', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Disconnect', exact: true }).click()
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(page.getByText('Not connected', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'MariaDB :13306', exact: true }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await expect(page.getByRole('tab', { name: /SQL 2/ })).toBeVisible()
  expect(await page.evaluate(() => (window as any).__executions)).toBe(1)
  await expect(page.getByRole('button', { name: /▶ Run/ })).toBeEnabled()
})

for (const preset of ['PostgreSQL :15432', 'MariaDB :13306', 'MySQL :13307']) {
  test(`reviews and creates a database with explicit context handoff on ${preset}`, async ({ page }) => {
    await page.getByRole('button', { name: preset, exact: true }).click()
    await page.getByRole('button', { name: 'Connect →', exact: true }).click()
    await page.getByRole('button', { name: 'Begin', exact: true }).click()
    await expect(page.getByText('Transaction open', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'New database', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Create database', exact: true })
    if (preset.startsWith('PostgreSQL')) await expect(dialog.locator('.permission-note')).toContainText('CREATEDB')
    await dialog.getByLabel('Database name', { exact: true }).fill('qa_new_database')
    await dialog.getByRole('button', { name: 'Review SQL', exact: true }).click()
    await expect(dialog.locator('pre')).toContainText('CREATE DATABASE')
    expect(await page.evaluate(() => (window as any).__databaseCreates ?? 0)).toBe(0)
    const create = dialog.getByRole('button', { name: 'Create database', exact: true })
    await expect(create).toBeDisabled()
    await dialog.getByLabel('Type database name to confirm').fill('QA_NEW_DATABASE')
    await expect(create).toBeDisabled()
    await dialog.getByLabel('Type database name to confirm').fill('qa_new_database')
    if (preset.startsWith('PostgreSQL')) await page.screenshot({ path: 'test-results/database-creation-review.png', fullPage: true })
    await create.click()
    await expect(dialog.getByRole('status')).toContainText('Database qa_new_database created.')
    expect(await page.evaluate(() => (window as any).__databaseCreates)).toBe(1)
    if (preset.startsWith('PostgreSQL')) {
      await dialog.getByRole('button', { name: 'Set up connection' }).click()
      await expect(page.getByLabel('Database name', { exact: true })).toHaveValue('qa_new_database')
      await expect(page.getByLabel('Host', { exact: true })).toHaveValue('127.0.0.1')
      await expect(page.getByLabel('Password', { exact: true })).toHaveValue('')
      await page.getByRole('button', { name: 'Back to workspace', exact: true }).click()
      await expect(page.locator('.context-bar')).toContainText('querylight_test')
    } else {
      await dialog.getByRole('button', { name: 'Done', exact: true }).click()
      await expect(page.getByRole('combobox', { name: 'Database', exact: true })).toHaveValue('querylight_test')
      await expect(page.getByRole('combobox', { name: 'Database', exact: true }).getByRole('option', { name: 'qa_new_database', exact: true })).toHaveCount(1)
    }
    await expect(page.getByText('Transaction open', { exact: true })).toBeVisible()
    await expect(page.getByRole('tab', { name: /SQL 1/ })).toBeVisible()
  })
}

test('database creation surfaces permissions and duplicates while retaining review', async ({ page }) => {
  await page.getByRole('button', { name: 'PostgreSQL :15432', exact: true }).click()
  await page.getByRole('button', { name: 'Connect →', exact: true }).click()
  await page.getByRole('button', { name: 'New database', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Create database', exact: true })
  await dialog.getByLabel('Database name', { exact: true }).fill('qa_denied')
  await dialog.getByRole('button', { name: 'Review SQL', exact: true }).click()
  await dialog.getByLabel('Type database name to confirm').fill('qa_denied')
  await page.evaluate(() => { (window as any).__databaseOutcome = 'permission' })
  await dialog.getByRole('button', { name: 'Create database', exact: true }).click()
  await expect(dialog.getByRole('alert')).toContainText('CREATEDB')
  await expect(dialog.locator('pre')).toContainText('qa_denied')
  await page.evaluate(() => { (window as any).__databaseOutcome = 'exists' })
  await dialog.getByRole('button', { name: 'Create database', exact: true }).click()
  await expect(dialog.getByRole('alert')).toContainText('already exists')
  await expect(dialog.getByRole('alert')).toContainText('Database name already in use')
  await expect(dialog.getByRole('button', { name: 'Create database', exact: true })).toBeDisabled()
  await page.screenshot({ path: 'test-results/database-creation-duplicate.png', fullPage: true })
  await dialog.getByRole('button', { name: 'Choose another name', exact: true }).click()
  await expect(dialog.getByLabel('Database name', { exact: true })).toHaveValue('qa_denied')
  await expect(dialog.getByRole('alert')).toHaveCount(0)
  await dialog.getByLabel('Database name', { exact: true }).fill('qa_available')
  await dialog.getByRole('button', { name: 'Review SQL', exact: true }).click()
  await expect(dialog.getByLabel('Type database name to confirm')).toHaveValue('')
  await expect(dialog.getByRole('button', { name: 'Create database', exact: true })).toBeDisabled()
})

test('uncertain database creation blocks replay and permits explicit inspection', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: 'New database', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Create database', exact: true })
  await dialog.getByLabel('Database name', { exact: true }).fill('qa_uncertain')
  await dialog.getByRole('button', { name: 'Review SQL', exact: true }).click()
  await dialog.getByLabel('Type database name to confirm').fill('qa_uncertain')
  await page.evaluate(() => { (window as any).__databaseOutcome = 'unknown' })
  await dialog.getByRole('button', { name: 'Create database', exact: true }).click()
  await expect(dialog.getByRole('alert')).toContainText('could not be confirmed')
  await expect(dialog.getByRole('button', { name: 'Create database', exact: true })).toBeDisabled()
  await expect(dialog.getByRole('button', { name: 'Back', exact: true })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Check database' }).click()
  await expect(dialog.getByRole('status')).toContainText('does not prove which request created it')
  expect(await page.evaluate(() => (window as any).__databaseCreates)).toBe(1)
  expect(await page.evaluate(() => (window as any).__databaseChecks)).toBe(1)
})

test('database creation review does not apply underlying table drafts by shortcut', async ({ page }) => {
  await connect(page)
  await page.getByRole('button', { name: '▦ grid_rows', exact: true }).click()
  await page.getByRole('gridcell', { name: 'Synthetic row 1', exact: true }).click()
  await page.getByRole('button', { name: 'Edit local draft' }).click()
  await page.getByRole('textbox', { name: 'Draft value' }).fill('Still a draft')
  await page.getByRole('button', { name: 'Queue draft' }).click()
  await page.getByRole('button', { name: 'New database', exact: true }).click()
  await page.keyboard.press('ControlOrMeta+s')
  expect(await page.evaluate(() => (window as any).__applies ?? 0)).toBe(0)
  expect(await page.evaluate(() => (window as any).__databaseCreates ?? 0)).toBe(0)
  await page.getByRole('dialog', { name: 'Create database', exact: true }).getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(page.locator('.draft-bar')).toContainText('1 changed cells')
})
