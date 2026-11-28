import { expect, test, type Page } from '@playwright/test'

// Deliberate browser-only Wails mock. Go integration tests exercise real engines;
// these checks cover UI state, virtualization, focus, and stale response guards.
async function bridge(page: Page) {
  await page.addInitScript(() => {
    let next = 0
    const operations = new Map<string, any>()
    const editors = new Map<string, string>()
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
    const connection = (cfg: any) => ({
      id: `connection-${++next}`,
      name: cfg.name,
      address: `${cfg.host}:${cfg.port}`,
      version: cfg.port === 13306 ? '11.4.12-MariaDB' : '8.4.11',
      database: cfg.database,
      tls: cfg.tls,
    })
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
    const App = {
      ListRecovery: async () => ({ ...recovery(), error: null }),
      SetRecoveryEnabled: async (enabled: boolean) => {
        const state = enabled ? { epoch: 'test-epoch', drafts: [] } : { epoch: '', drafts: [] }
        saveRecovery(state)
        return { ...state, error: null }
      },
      CheckpointSQL: async (_epoch: string, draft: any) => {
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
      Disconnect: async () => ({ error: null }),
      ListSchemas: async () => ({
        schemas: ['information_schema', 'querylight_test'],
        tables: [],
        error: null,
      }),
      ListTables: async () => ({
        schemas: [],
        tables: ['grid_rows', 'value_samples', 'empty_table', 'wide_table', 'large_cells'].map(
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
        for (const change of req.changes) savedLabels.set(change.row, change.text)
        return start({ ...rows(0), affectedRows: String(req.changes.length) })
      },
      StartExecution: async (req: any) => {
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
      ClipboardSetText: async (value: string) => {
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
  await expect(toggle).not.toBeChecked()
  await toggle.click()
  await expect(toggle).toBeChecked()
  await connect(page)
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
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(page.getByRole('tab', { name: 'SQL 2', exact: false })).toHaveCount(0)

  await page.getByRole('button', { name: 'Connections', exact: true }).click()
  await expect(restore).toHaveCount(0)
  await toggle.click()
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(toggle).not.toBeChecked()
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
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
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
  await page.getByRole('button', { name: 'Continue', exact: true }).click()
  await expect(page.getByText('No rows returned.')).toBeVisible()
  await expect(page.getByRole('tab', { name: /SQL 1/ })).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => (window as any).__released ?? 0)).toBeGreaterThan(0)
  await expect(page.getByText('No rows returned.')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
})
