<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import CSVImport from './components/CSVImport.vue'
import ResultsGrid from './components/ResultsGrid.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import AccessManager from './components/AccessManager.vue'
import TableStructure from './components/TableStructure.vue'
import DropTable from './components/DropTable.vue'
import RenameTable from './components/RenameTable.vue'
import CreateObject from './components/CreateObject.vue'
import CreateDatabase from './components/CreateDatabase.vue'
import InsertRow from './components/InsertRow.vue'
import { EventsOn } from '../wailsjs/runtime/runtime'
import DraftReview from './components/DraftReview.vue'
import QueryHistory from './components/QueryHistory.vue'
import TablePreviewFilters from './components/TablePreviewFilters.vue'
import SavedQueries from './components/SavedQueries.vue'
import { useSQLRecovery, type SQLDraft } from './features/sql-recovery'
import { application } from '../wailsjs/go/models'
import { pendingRows, stageDraft, type Drafts } from './features/table-drafts'
import {
  db,
  checked,
  message,
  DatabaseError,
  type Config,
  type Connection,
  type Failure,
  type Result,
  type Table,
} from './services/database'

type PreviewOptions = Pick<application.TablePreviewRequest, 'filters' | 'sortColumn' | 'sortDirection' | 'offset' | 'pageSize'>
const defaultPreview: PreviewOptions = { filters: [], sortColumn: '', sortDirection: '', offset: 0, pageSize: 0 }

interface Tab {
  preview?: PreviewOptions
  previousOffsets?: number[]
  inspectionReady?: boolean
  filtersOpen?: boolean
  drafts: Drafts
  deletes?: number[]
  inserts?: application.InsertDraft[]
  id: string
  kind: 'sql' | 'table'
  title: string
  schema: string
  table?: string
  tableType?: string
  tableView?: 'data' | 'structure'
  editorID?: string
  transactionState?: string
  transactionNotice?: string
  sql: string
  edited?: boolean
  closing?: boolean
  recoveryStatus?: string
  mode: 'rows' | 'statement'
  result?: Result
  error?: Failure
  busy: boolean
  applying?: boolean
  applyNotice?: string
  lost: boolean
  operation: string
  generation: number
}
const SqlEditor = defineAsyncComponent(() => import('./components/SqlEditor.vue'))
interface Workspace {
  connection: Connection
  schemas: string[]
  schema: string
  tables: Table[]
  tabs: Tab[]
  activeTab: string
  search: string
  metadataBusy: boolean
  metadataGeneration: number
  history?: application.HistoryReply
  historyBusy: boolean
  historyError: string
  historyOpen?: boolean
  savedQueries: application.SavedQuery[]
  savedQueriesBusy: boolean
  savedQueriesError: string
  savedQueriesOpen?: boolean
  sqlSettingsOpen?: boolean
  error: string
}
const workspaces = reactive<Workspace[]>([])
const activeConnection = ref('')
const workspace = computed(() => workspaces.find((w) => w.connection.id === activeConnection.value))
const activeTab = computed(() =>
  workspace.value?.tabs.find((t) => t.id === workspace.value?.activeTab),
)
const recovery = useSQLRecovery()
const preferences = ref({ version: 1, sqlMode: 'rows', pageSize: 500 })
const preferencesBusy = ref(false)
const preferencesError = ref('')
async function syncPreferences(next?: application.Preferences) {
  if (preferencesBusy.value) return
  preferencesBusy.value = true
  preferencesError.value = ''
  try {
    const reply = checked(await (next ? db.SavePreferences(next) : db.GetPreferences()))
    preferences.value = reply.preferences
  } catch (reason) {
    preferencesError.value = message(reason)
  } finally {
    preferencesBusy.value = false
  }
}
function changePreference(key: 'sqlMode' | 'pageSize', event: Event) {
  const input = event.target as HTMLSelectElement
  const value = key === 'pageSize' ? Number(input.value) : input.value
  input.value = String(preferences.value[key])
  void syncPreferences({ ...preferences.value, [key]: value })
}
const { epoch: recoveryEpoch, busy: recoveryBusy, error: recoveryError } = recovery
const recoveryTimers = new Map<string, ReturnType<typeof setTimeout>>()
const recoverableDrafts = computed(() => recovery.drafts.value.filter(
  (draft) => !workspaces.some((w) => w.tabs.some((tab) => tab.id === draft.id)),
))
const manager = ref(true)
const connectionBusy = ref(false)
const profilesLoading = ref(false)
const profilesError = ref('')
const profiles = ref<application.SavedProfile[]>([])
const profileID = ref('')
const rememberPassword = ref(false)
const connectionForm = ref<HTMLFormElement>()
const connectionError = ref('')
const connectionSuccess = ref('')
const openingTab = ref(false)
const disconnecting = ref(false)
const confirm = ref<{ title: string; body: string; acceptLabel?: string; destructive?: boolean; action: () => void }>()
const reviewing = ref<Tab>()
const closeToken = ref('')
const closing = ref(false)
const closeError = ref('')
let stopCloseListener: (() => void) | undefined
async function keepWorking() {
  if (closing.value) return
  const token = closeToken.value
  try {
    await db.CancelApplicationClose(token)
    if (closeToken.value === token) closeToken.value = ''
  } catch (error) { closeError.value = message(error) }
}
async function closeApplication() {
  if (closing.value || !closeToken.value) return
  closing.value = true
  closeError.value = ''
  try {
    await Promise.all(workspaces.flatMap((w) => w.tabs.map((tab) => checkpoint(w, tab))))
    checked(await db.ConfirmApplicationClose(closeToken.value))
  }
  catch (error) { closeError.value = message(error); closing.value = false }
}
function queueDraft(w: Workspace, tab: Tab, row: number, col: number, text: string, isNull: boolean) {
  if (!tab.result || !tab.inspectionReady || tab.busy || tab.error?.outcomeUnknown) return
  try {
    tab.drafts = stageDraft(tab.result, tab.drafts, row, col, text, isNull)
    w.error = ''
  } catch (error) { w.error = message(error) }
}
const addingRow = ref<Tab>()
const importing = ref<{ workspace: Workspace; tab: Tab }>()
function completeCSVImport(count: string) {
  const target = importing.value
  importing.value = undefined
  if (!target) return
  target.tab.applyNotice = `Imported ${count} ${count === '1' ? 'row' : 'rows'}.`
  void run(target.workspace, target.tab)
}
function checkCSVOutcome() {
  if (importing.value) importing.value.tab.inspectionReady = false
}

const creating = ref<{ workspace: Workspace; kind: 'schema' | 'table' }>()
const databaseWorkspace = ref<Workspace>()
function databaseCreated() {
  const w = databaseWorkspace.value
  if (w && workspaces.includes(w) && w.connection.engine !== 'postgresql') void loadSchemas(w)
}
function setupDatabaseConnection(name: string) {
  const w = databaseWorkspace.value
  if (!w) return
  const separator = w.connection.address.lastIndexOf(':')
  Object.assign(form, {
    name: `${w.connection.name} / ${name}`.slice(0, 100),
    engine: w.connection.engine ?? 'mysql', host: w.connection.address.slice(0, separator).replace(/^\[|\]$/g, ''),
    port: Number(w.connection.address.slice(separator + 1)), user: '', password: '', database: name, tls: w.connection.tls,
  })
  profileID.value = ''
  rememberPassword.value = false
  connectionError.value = ''
  connectionSuccess.value = 'Enter credentials to connect to the new database. Your existing workspace is still open.'
  databaseWorkspace.value = undefined
  manager.value = true
}
const renaming = ref<{ workspace: Workspace; tab: Tab }>()
const accessWorkspace = ref<Workspace>()
function refreshAfterDesign(owner: Workspace, tab: Tab) {
  tab.result = undefined
  tab.inspectionReady = false
  tab.preview = undefined
  tab.previousOffsets = undefined
  void run(owner, tab)
}
const dropping = ref<{ workspace: Workspace; tab: Tab }>()
async function completeDrop() {
  const target = dropping.value
  dropping.value = undefined
  if (!target || !workspaces.includes(target.workspace)) return
  await Promise.all([closeTab(target.workspace, target.tab), loadTables(target.workspace)])
}
function checkDropOutcome() {
  const target = dropping.value
  if (!target) return
  target.tab.result = undefined
  target.tab.inspectionReady = false
  void loadTables(target.workspace)
}
async function completeRename(name: string) {
  const target = renaming.value
  renaming.value = undefined
  if (!target || !workspaces.includes(target.workspace)) return
  const { workspace: owner, tab } = target
  tab.table = name
  tab.title = name
  tab.result = undefined
  tab.applyNotice = undefined
  tab.inspectionReady = false
  tab.preview = undefined
  tab.previousOffsets = undefined
  await Promise.all([loadTables(owner), run(owner, tab)])
}
function checkRenameOutcome() {
  const target = renaming.value
  if (!target) return
  target.tab.inspectionReady = false
  void loadTables(target.workspace)
}
function createdObject(schema: string) {
  const target = creating.value?.workspace
  creating.value = undefined
  if (target && workspaces.includes(target)) {
    target.schema = schema
    void loadSchemas(target)
  }
}
function pendingDraftRows(tab: Tab) {
  return pendingRows(tab.drafts) + (tab.inserts?.length ?? 0) + (tab.deletes?.length ?? 0)
}
function clearDrafts(tab: Tab) {
  tab.drafts = {}
  tab.inserts = []
  tab.deletes = []
}
function queueDelete(tab: Tab, row: number) {
  if (!tab.inspectionReady || tab.busy || tab.error?.outcomeUnknown) return
  const previous = tab.deletes ?? []
  if (previous.includes(row)) {
    tab.deletes = previous.filter(position => position !== row)
  } else if (Object.values(tab.drafts).some(draft => draft.row === row) || previous.length >= 256) {
    tab.error = { code: 'validation', message: 'Clear edits for this row before deleting it. Each batch supports up to 256 deletions.', sessionLost: false, outcomeUnknown: false }
  } else {
    tab.deletes = [...previous, row]
  }
}
function queueInsert(row: application.InsertDraft) {
  const tab = addingRow.value
  if (!tab) return
  const next = [...(tab.inserts ?? []), row]
  if (next.length > 32 || new TextEncoder().encode(JSON.stringify([tab.drafts, next])).length > 1024 * 1024) {
    tab.error = { code: 'limit', message: 'Draft batches are limited to 32 new rows and 1 MiB.', sessionLost: false, outcomeUnknown: false }
    addingRow.value = undefined
    return
  }
  tab.inserts = next
  addingRow.value = undefined
}
function discardDrafts(tab: Tab) {
  if (tab.busy) return
  confirm.value = { title: 'Discard local drafts?', body: 'This removes the active table tab’s local drafts.', action: () => { clearDrafts(tab) } }
}
function refreshTable(w: Workspace, tab: Tab) {
  if (tab.busy) return
  tab.applyNotice = undefined
  if (!pendingDraftRows(tab)) { void run(w, tab); return }
  confirm.value = { title: 'Discard drafts and refresh?', body: 'Refreshing replaces this preview and discards its local drafts. Keep working to retain them.', action: () => { clearDrafts(tab); void run(w, tab) } }
}
const blankConnection: Config = {
  engine: 'mysql',
  name: '',
  host: '127.0.0.1',
  port: 3306,
  user: '',
  password: '',
  database: '',
  tls: true,
}
const form = reactive<Config>({ ...blankConnection })
const savedProfile = computed(() => profiles.value.find((profile) => profile.id === profileID.value))
const matchesSavedProfile = computed(() => {
  const saved = savedProfile.value?.connection
  return Boolean(saved && (saved.engine || 'mysql') === form.engine && saved.name === form.name && saved.host === form.host &&
    saved.port === form.port && saved.user === form.user && saved.database === form.database &&
    saved.tls === form.tls)
})
const useSavedPassword = computed(() => matchesSavedProfile.value &&
  Boolean(savedProfile.value?.passwordSaved && rememberPassword.value && !form.password))
const filteredTables = computed(
  () =>
    workspace.value?.tables.filter((t) =>
      t.name.toLowerCase().includes(workspace.value!.search.toLowerCase()),
    ) ?? [],
)
function selectConnection(id: string) {
  activeConnection.value = id
  manager.value = false
}
let alive = true
let sqlNumber = 0
const bridgeAvailable = Boolean((window as unknown as { go?: unknown }).go)

async function loadProfiles() {
  if (!bridgeAvailable) return
  profilesLoading.value = true
  profilesError.value = ''
  try {
    profiles.value = checked(await db.ListProfiles()).profiles ?? []
  } catch (error) {
    profilesError.value = message(error)
  } finally {
    profilesLoading.value = false
  }
}
function selectProfile(id: string) {
  profileID.value = id
  const profile = savedProfile.value
  Object.assign(form, blankConnection, profile?.connection)
  rememberPassword.value = Boolean(profile?.passwordSaved)
  connectionError.value = ''
  connectionSuccess.value = ''
}
function updateProfile(profile: application.SavedProfile) {
  const index = profiles.value.findIndex((p) => p.id === profile.id)
  if (index < 0) profiles.value.push(profile)
  else profiles.value[index] = profile
  selectProfile(profile.id)
}
async function withProfiles(action: () => Promise<void>) {
  if (connectionBusy.value) return
  connectionBusy.value = true
  connectionError.value = ''
  connectionSuccess.value = ''
  try {
    await action()
  } catch (error) {
    connectionError.value = message(error)
  } finally {
    connectionBusy.value = false
  }
}
async function saveProfile() {
  if (!connectionForm.value?.reportValidity()) return
  await withProfiles(async () => {
    const { password, ...connection } = form
    const passwordMode = !rememberPassword.value ? 'forget' : password ? 'remember' : 'keep'
    if (rememberPassword.value && !password && !savedProfile.value?.passwordSaved) {
      throw new Error('Enter a password to remember it.')
    }
    const reply = await db.SaveProfile(new application.SaveProfileRequest({
      id: profileID.value, connection, passwordMode, password: passwordMode === 'remember' ? password : '',
    }))
    if (reply.profile) {
      updateProfile(reply.profile)
      if (!rememberPassword.value || reply.error) form.password = password
    }
    checked(reply)
    connectionSuccess.value = 'Connection saved.'
  })
}
async function importProfile() {
  await withProfiles(async () => {
    const reply = checked(await db.ImportProfile())
    if (reply.cancelled) return
    if (!reply.profile) throw new Error('The connection file did not contain a profile.')
    updateProfile(reply.profile)
    connectionSuccess.value = 'Connection imported. Review the settings and enter your password.'
  })
}
async function exportProfile() {
  if (!profileID.value) return
  await withProfiles(async () => {
    const reply = checked(await db.ExportProfile(profileID.value))
    if (!reply.cancelled) connectionSuccess.value = 'Connection settings exported without a password.'
  })
}
function requestDeleteProfile() {
  const profile = savedProfile.value
  if (!profile) return
  confirm.value = {
    title: `Delete ${profile.connection.name}?`,
    body: 'This removes the saved connection and its stored password from this device.',
    action: () => void withProfiles(async () => {
      checked(await db.DeleteProfile(profile.id))
      profiles.value = profiles.value.filter((p) => p.id !== profile.id)
      selectProfile('')
      connectionSuccess.value = 'Saved connection deleted.'
    }),
  }
}
function changeEngine(event: Event) {
  const engine = (event.target as HTMLSelectElement).value
  if (engine === form.engine) return
  if (form.port === 3306 || form.port === 5432) form.port = engine === 'postgresql' ? 5432 : 3306
  form.engine = engine
}
const fixturePresets = {
  mariadb: { name: 'Local MariaDB', port: 13306, engine: 'mysql' },
  mysql: { name: 'Local MySQL', port: 13307, engine: 'mysql' },
  postgresql: { name: 'Local PostgreSQL', port: 15432, engine: 'postgresql' },
}
function preset(engine: keyof typeof fixturePresets) {
  selectProfile('')
  Object.assign(form, {
    ...fixturePresets[engine],
    host: '127.0.0.1',
    user: 'querylight',
    password: 'querylight-local-only',
    database: 'querylight_test',
    tls: false,
  })
  connectionError.value = ''
  connectionSuccess.value = ''
}
async function connect(testOnly: boolean) {
  if (connectionBusy.value) return
  connectionBusy.value = true
  connectionError.value = ''
  connectionSuccess.value = ''
  try {
    if (rememberPassword.value && savedProfile.value?.passwordSaved && !form.password && !useSavedPassword.value) {
      throw new Error('Save the updated settings or enter a temporary password to connect.')
    }
    const reply = checked(
      await (useSavedPassword.value
        ? db.ConnectSaved(profileID.value, savedProfile.value!.connection, testOnly)
        : testOnly ? db.TestConnection({ ...form }) : db.Connect({ ...form })),
    )
    if (!reply.connection) throw new Error('The server did not return a connection.')
    if (testOnly) {
      connectionSuccess.value = `Connection verified · ${reply.connection.version}`
      return
    }
    const w: Workspace = reactive({
      connection: reply.connection,
      schemas: [],
      schema: reply.connection.engine === 'postgresql' ? 'public' : reply.connection.database,
      tables: [],
      tabs: [],
      activeTab: '',
      search: '',
      metadataBusy: false,
      metadataGeneration: 0,
      historyBusy: false,
      historyError: '',
      savedQueries: [],
      savedQueriesBusy: false,
      savedQueriesError: '',
      error: '',
    })
    workspaces.push(w)
    activeConnection.value = w.connection.id
    manager.value = false
    form.password = ''
    await Promise.all([loadSchemas(w), loadHistory(w)])
    await newSQL(w)
  } catch (error) {
    connectionError.value = message(error)
  } finally {
    connectionBusy.value = false
  }
}
async function loadSchemas(w: Workspace) {
  const generation = ++w.metadataGeneration
  w.metadataBusy = true
  w.error = ''
  try {
    const reply = checked(await db.ListSchemas(w.connection.id))
    if (generation !== w.metadataGeneration || !workspaces.includes(w)) return
    w.schemas = reply.schemas ?? []
    if (!w.schemas.includes(w.schema))
      w.schema =
        w.schemas.find(
          (s) => !['information_schema', 'performance_schema', 'mysql', 'sys'].includes(s),
        ) ??
        w.schemas[0] ??
        ''
  } catch (error) {
    if (generation === w.metadataGeneration) w.error = message(error)
  } finally {
    if (generation === w.metadataGeneration) w.metadataBusy = false
  }
  if (w.schema && generation === w.metadataGeneration) await loadTables(w)
}
async function loadTables(w: Workspace) {
  const generation = ++w.metadataGeneration
  const schema = w.schema
  w.metadataBusy = true
  w.error = ''
  w.tables = []
  try {
    const reply = checked(await db.ListTables(w.connection.id, schema))
    if (generation === w.metadataGeneration) w.tables = reply.tables ?? []
  } catch (error) {
    if (generation === w.metadataGeneration) w.error = message(error)
  } finally {
    if (generation === w.metadataGeneration) w.metadataBusy = false
  }
}
async function loadHistory(w: Workspace, request = () => db.ListHistory(w.connection.id)) {
  if (w.historyBusy) return
  w.historyBusy = true
  w.historyError = ''
  try {
    w.history = checked(await request())
  } catch (error) {
    w.historyError = message(error)
  } finally {
    w.historyBusy = false
  }
}
function showHistory(w: Workspace) {
  w.historyOpen = true
  void loadHistory(w)
}
async function openHistoryEntry(w: Workspace, entry: application.HistoryEntry) {
  if (await newSQL(w, entry)) w.historyOpen = false
  else w.historyError = w.error || 'Could not open this query in a new SQL tab.'
}
function clearHistory(w: Workspace) {
  confirm.value = {
    title: 'Clear query history?',
    body: `This deletes the saved query history for ${w.connection.name} on this device.`,
    action: () => void loadHistory(w, () => db.ClearHistory(w.connection.id)),
  }
}
async function loadSavedQueries(w: Workspace, request = () => db.ListSavedQueries(w.connection.id)) {
  if (w.savedQueriesBusy) return
  w.savedQueriesBusy = true
  w.savedQueriesError = ''
  try {
    w.savedQueries = checked(await request()).queries ?? []
  } catch (error) {
    w.savedQueriesError = message(error)
  } finally {
    w.savedQueriesBusy = false
  }
}
function showSavedQueries(w: Workspace) {
  w.savedQueriesOpen = true
  void loadSavedQueries(w)
}
function saveCurrentQuery(w: Workspace, tab: Tab, name: string) {
  if (!tab.editorID || tab.closing || !tab.sql.trim()) return
  void loadSavedQueries(w, () => db.SaveQuery({ editorID: tab.editorID!, name, sql: tab.sql, mode: tab.mode }))
}
async function openSavedQuery(w: Workspace, query: application.SavedQuery) {
  if (await newSQL(w, query)) w.savedQueriesOpen = false
  else w.savedQueriesError = w.error || 'Could not open this saved query.'
}
function deleteSavedQuery(w: Workspace, query: application.SavedQuery) {
  confirm.value = {
    title: `Delete ${query.name}?`,
    body: 'This removes the saved query from this device.',
    acceptLabel: 'Delete query',
    action: () => void loadSavedQueries(w, () => db.DeleteSavedQuery(w.connection.id, query.id)),
  }
}
function recoveryTarget(draft: SQLDraft) {
  return workspaces.find((w) => w.connection.address === draft.address &&
    (w.connection.engine || 'mysql') === (draft.engine || 'mysql') &&
    (draft.engine !== 'postgresql' || w.connection.database === draft.database) &&
    (!draft.schema || w.schemas.includes(draft.schema)))
}
async function restoreDraft(draft: SQLDraft) {
  const w = recoveryTarget(draft)
  if (!w) return
  recoveryError.value = ''
  if (await newSQL(w, { ...draft, recoveryID: draft.id })) selectConnection(w.connection.id)
  else recoveryError.value = w.error || 'Could not restore this SQL tab.'
}
function cancelCheckpoint(tab: Tab) {
  clearTimeout(recoveryTimers.get(tab.id))
  recoveryTimers.delete(tab.id)
}
async function checkpoint(w: Workspace, tab: Tab) {
  cancelCheckpoint(tab)
  if (tab.kind !== 'sql' || tab.closing || !tab.edited || !recoveryEpoch.value) return
  const sql = tab.sql
  const mode = tab.mode
  tab.recoveryStatus = 'Saving recovery copy…'
  try {
    await recovery.checkpoint({
      id: tab.id, address: w.connection.address, schema: tab.schema, sql, mode,
      engine: w.connection.engine,
      database: w.connection.engine === 'postgresql' ? w.connection.database : undefined,
    })
    if (tab.sql === sql && tab.mode === mode) tab.recoveryStatus = sql.trim() ? 'Recovery copy saved' : ''
  } catch (error) {
    tab.recoveryStatus = message(error)
    throw error
  }
}
function scheduleCheckpoint(w: Workspace, tab: Tab) {
  cancelCheckpoint(tab)
  if (tab.closing || !tab.edited || !recoveryEpoch.value || disconnecting.value) return
  tab.recoveryStatus = 'Saving recovery copy…'
  recoveryTimers.set(tab.id, setTimeout(() => {
    void checkpoint(w, tab).catch(() => {})
  }, 250))
}
function editSQL(w: Workspace, tab: Tab, text: string) {
  tab.sql = text
  tab.edited = true
  scheduleCheckpoint(w, tab)
}
function toggleRecovery(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const enabled = input.checked
  input.checked = Boolean(recoveryEpoch.value)
  changeRecovery(enabled)
}
function changeRecovery(enabled: boolean) {
  if (enabled) {
    void enableRecovery()
    return
  }
  confirm.value = {
    title: 'Turn off SQL recovery?',
    body: 'This deletes saved recovery copies. SQL text in open tabs stays available until you close them.',
    action: () => void recovery.setEnabled(false),
  }
}
async function enableRecovery() {
  if (await recovery.setEnabled(true)) {
    for (const w of workspaces) {
      for (const tab of w.tabs) scheduleCheckpoint(w, tab)
    }
  }
}
function requestDiscardDraft(draft: SQLDraft) {
  confirm.value = {
    title: 'Discard recovered SQL?',
    body: 'This deletes the saved copy of this SQL tab.',
    action: () => void recovery.discard(draft.id).catch((error) => { recoveryError.value = message(error) }),
  }
}
function makeTab(kind: 'sql' | 'table', schema: string): Tab {
  return reactive({
    id: crypto.randomUUID(),
    drafts: {},
    kind,
    title: '',
    schema,
    sql: 'SELECT *\nFROM value_samples\nLIMIT 100;',
    mode: preferences.value.sqlMode === 'statement' ? 'statement' : 'rows',
    busy: false,
    lost: false,
    operation: '',
    generation: 0,
  })
}
async function newSQL(w = workspace.value, initial?: { schema: string; sql: string; mode: string; recoveryID?: string }) {
  if (!w || openingTab.value) return
  if (w.tabs.length >= 8) {
    w.error = 'Close a tab before opening another (maximum 8 per workspace).'
    return
  }
  openingTab.value = true
  const schema = initial?.schema ?? w.schema
  try {
    const reply = checked(await db.OpenEditor(w.connection.id, schema))
    if (!workspaces.includes(w)) {
      await db.CloseEditor(reply.id)
      return
    }
    const tab = makeTab('sql', schema)
    tab.editorID = reply.id
    tab.title = `SQL ${++sqlNumber}`
    if (initial) {
      tab.sql = initial.sql
      tab.mode = initial.mode === 'statement' ? 'statement' : 'rows'
      if (initial.recoveryID) {
        tab.id = initial.recoveryID
        tab.edited = true
        tab.recoveryStatus = 'Recovered SQL · review before running'
      }
    } else if (w.connection.engine === 'postgresql' || schema !== 'querylight_test') tab.sql = 'SELECT VERSION();'
    w.tabs.push(tab)
    w.activeTab = tab.id
    return true
  } catch (error) {
    w.error = message(error)
  } finally {
    openingTab.value = false
  }
}
async function openTable(table: Table) {
  const w = workspace.value
  if (!w) return
  const existing = w.tabs.find(
    (t) => t.kind === 'table' && t.schema === w.schema && t.table === table.name,
  )
  if (existing) {
    w.activeTab = existing.id
    return
  }
  if (w.tabs.length >= 8) {
    w.error = 'Close a tab before opening another (maximum 8 per workspace).'
    return
  }
  const tab = makeTab('table', w.schema)
  tab.title = table.name
  tab.table = table.name
  tab.tableType = table.type
  w.tabs.push(tab)
  w.activeTab = tab.id
  await run(w, tab)
}
function changePreviewFilters(w: Workspace, tab: Tab, filters: application.TablePreviewFilter[]) {
  void run(w, tab, { ...(tab.preview ?? defaultPreview), filters, offset: 0 }, '', [])
}
function changePreviewSort(w: Workspace, tab: Tab, column: string) {
  const preview = tab.preview ?? defaultPreview
  const direction = preview.sortColumn !== column ? 'asc' : preview.sortDirection === 'asc' ? 'desc' : ''
  void run(w, tab, { ...preview, sortColumn: direction ? column : '', sortDirection: direction, offset: 0 }, '', [])
}
function runTransaction(w: Workspace, tab: Tab, transaction: string) {
  const action = () => void run(w, tab, undefined, transaction)
  if (transaction !== 'commit') { action(); return }
  confirm.value = { title: 'Commit transaction?', body: 'This commits all changes in this SQL editor’s transaction.', acceptLabel: 'Commit transaction', action }
}
function pagePreview(w: Workspace, tab: Tab, next: boolean) {
  const previous = [...(tab.previousOffsets ?? [])]
  const offset = next ? tab.result?.nextOffset : previous.pop()
  if (offset === undefined || (next && offset === 0)) return
  if (next) previous.push(tab.preview?.offset ?? 0)
  void run(w, tab, { ...(tab.preview ?? defaultPreview), offset }, '', previous)
}
async function run(w: Workspace, tab: Tab, preview = tab.preview ?? defaultPreview, transaction = '', previousOffsets = tab.previousOffsets ?? []) {
  if (pendingDraftRows(tab)) return
  if (tab.busy || tab.lost || tab.closing || disconnecting.value || (tab.kind === 'sql' && !transaction && !tab.sql.trim())) return
  const generation = ++tab.generation
  const tablePreview = tab.kind === 'table'
  tab.busy = true
  tab.error = undefined
  if (tab.kind === 'table') tab.inspectionReady = false
  if (!tablePreview) tab.result = undefined
  try {
    if (tab.operation) {
      await db.ReleaseOperation(tab.operation)
      tab.operation = ''
    }
    const pageSize = preview.pageSize || preferences.value.pageSize
    const recordHistory = tab.kind === 'sql' && !transaction && Boolean(w.history?.enabled)
    const reply = checked(
      await (tab.kind === 'table'
        ? db.StartTablePreview(new application.TablePreviewRequest({
            connectionID: w.connection.id, schema: tab.schema, table: tab.table!, ...preview,
            pageSize,
          }))
        : db.StartExecution({ editorID: tab.editorID!, sql: tab.sql, mode: tab.mode, recordHistory, transaction })),
    )
    if (!alive || generation !== tab.generation || !w.tabs.includes(tab)) {
      await db.ReleaseOperation(reply.id)
      return
    }
    tab.operation = reply.id
    if (reply.historyError) w.historyError = reply.historyError.message
    else if (recordHistory && (w.historyOpen || w.history?.notice)) void loadHistory(w)
    while (alive && generation === tab.generation && w.tabs.includes(tab)) {
      const operation = await db.GetOperation(reply.id)
      if (generation !== tab.generation || !w.tabs.includes(tab)) return
      if (operation.status !== 'running') {
        if (operation.status === 'succeeded' && operation.result) {
          tab.result = operation.result
          if (tab.kind === 'table') tab.inspectionReady = true
          if (tablePreview) {
            tab.preview = { ...preview, pageSize }
            tab.previousOffsets = previousOffsets
          }
        }
        if (tab.kind === 'sql') {
          tab.transactionState = operation.transactionState
          tab.transactionNotice = operation.transactionNotice
        }
        tab.error = operation.error ?? undefined
        tab.lost = Boolean(operation.error?.sessionLost)
        break
      }
      await new Promise((resolve) => setTimeout(resolve, 180))
    }
  } catch (error) {
    if (generation === tab.generation) {
      tab.error =
        error instanceof DatabaseError
          ? error.details
          : { code: 'bridge', message: message(error), sessionLost: false, outcomeUnknown: true }
      tab.lost = tab.error.sessionLost
      if (tab.operation) void db.CancelOperation(tab.operation).catch(() => {})
    }
  } finally {
    if (generation === tab.generation) tab.busy = false
  }
}
function canApply(tab: Tab) {
  return tab.kind === 'table' && tab.inspectionReady && !tab.busy && !tab.error?.outcomeUnknown &&
    Boolean(tab.operation && pendingDraftRows(tab))
}
async function applyDrafts(w: Workspace, tab: Tab) {
  if (!canApply(tab) || disconnecting.value) return
  tab.applying = true
  tab.busy = true
  tab.error = undefined
  tab.applyNotice = undefined
  let applyID = ''
  let applied = false
  try {
    const reply = checked(await db.StartApply(new application.ApplyRequest({
      inspectionID: tab.operation,
      inserts: tab.inserts ?? [],
      deletes: tab.deletes ?? [],
      changes: Object.values(tab.drafts).map(({ row, col, value }) => ({
        row, column: col, text: value.value, null: value.kind === 'null',
      })),
    })))
    applyID = reply.id
    while (alive && w.tabs.includes(tab)) {
      const operation = await db.GetOperation(applyID)
      if (operation.status === 'succeeded' && operation.result) {
        clearDrafts(tab)
        tab.applyNotice = `Changes applied to ${operation.result.affectedRows} ${operation.result.affectedRows === '1' ? 'row' : 'rows'}.`
        applied = true
        break
      }
      if (operation.status !== 'running') {
        if (!operation.error || operation.error.code === 'expired') throw new Error('The apply result is unavailable.')
        tab.error = operation.error
        break
      }
      await new Promise((resolve) => setTimeout(resolve, 180))
    }
  } catch (error) {
    tab.error = error instanceof DatabaseError ? error.details : {
      code: 'apply_unknown',
      message: 'Apply could not be confirmed. Drafts are retained. Inspect the server before making further changes.',
      sessionLost: false,
      outcomeUnknown: true,
    }
  } finally {
    if (applyID) await db.ReleaseOperation(applyID).catch(() => {})
    tab.applying = false
    tab.busy = false
  }
  if (applied && alive && w.tabs.includes(tab)) await run(w, tab)
}
async function cancel(tab: Tab) {
  try {
    checked(await db.CancelOperation(tab.operation))
  } catch (error) {
    const w = workspace.value
    if (w) w.error = message(error)
  }
}
function requestClose(w: Workspace, tab: Tab) {
  if (tab.applying) return
  const action = () => {
    void closeTab(w, tab)
  }
  const hasTableDrafts = pendingDraftRows(tab) > 0
  const discardsEdits = hasTableDrafts || (tab.kind === 'sql' && tab.edited)
  if (tab.busy || tab.kind === 'sql' || hasTableDrafts) {
    const discardNote = hasTableDrafts ? 'This discards this table tab’s local drafts.'
      : discardsEdits ? 'Closing this SQL tab discards its text and any recovery copy.' : ''
    const runningNote = tab.busy ? 'This cancels running work and closes the session. A write may already have executed.' : ''
    confirm.value = {
      title: `Close ${tab.title}?`,
      body: [discardNote, runningNote, tab.transactionState === 'open' || tab.transactionState === 'failed' ? 'Closing the session rolls back its open transaction.' : ''].filter(Boolean).join(' ') || 'This closes the SQL editor.',
      acceptLabel: discardsEdits ? 'Discard and close' : 'Close tab',
      destructive: Boolean(discardsEdits || tab.busy),
      action,
    }
  } else action()
}
async function closeTab(w: Workspace, tab: Tab) {
  if (tab.closing) return
  tab.closing = true
  cancelCheckpoint(tab)
  if (tab.edited && recoveryEpoch.value) {
    try {
      await recovery.discard(tab.id)
    } catch (error) {
      tab.closing = false
      w.error = message(error)
      return
    }
  }
  ++tab.generation
  w.tabs = w.tabs.filter((t) => t.id !== tab.id)
  if (w.activeTab === tab.id) w.activeTab = w.tabs.at(-1)?.id ?? ''
  try {
    if (tab.operation) await db.ReleaseOperation(tab.operation)
    if (tab.editorID) await db.CloseEditor(tab.editorID)
  } catch (error) {
    w.error = message(error)
  }
}
function requestDisconnect(w: Workspace) {
  if (w.tabs.some((tab) => tab.applying)) return
  confirm.value = {
    title: `Disconnect ${w.connection.name}?`,
    body: (recoveryEpoch.value
      ? 'This closes all tabs and cancels running work. Edited SQL is kept for recovery. Table drafts are discarded.'
      : 'This closes all tabs, discards their SQL text and local table drafts, and cancels running work.') +
      (w.tabs.some(tab => tab.transactionState === 'open' || tab.transactionState === 'failed') ? ' Closing the sessions rolls back open transactions.' : ''),
    action: () => {
      void disconnect(w)
    },
  }
}
async function disconnect(w: Workspace) {
  disconnecting.value = true
  try {
    await Promise.all(w.tabs.map((tab) => checkpoint(w, tab)))
    checked(await db.Disconnect(w.connection.id))
    for (const t of w.tabs) ++t.generation
    workspaces.splice(workspaces.indexOf(w), 1)
    if (activeConnection.value === w.connection.id)
      activeConnection.value = workspaces[0]?.connection.id ?? ''
    if (!workspaces.length) manager.value = true
  } catch (error) {
    w.error = message(error)
  } finally {
    disconnecting.value = false
  }
}
function acceptConfirm() {
  const action = confirm.value?.action
  confirm.value = undefined
  action?.()
}
function keydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (!databaseWorkspace.value && !closeToken.value && !closing.value && !event.repeat && !event.isComposing && !confirm.value && !reviewing.value &&
        !manager.value && workspace.value && activeTab.value)
      void applyDrafts(workspace.value, activeTab.value)
  }
}
onMounted(() => {
  window.addEventListener('keydown', keydown)
  if ((window as unknown as { runtime?: unknown }).runtime) {
    stopCloseListener = EventsOn('querylight:close-requested', (token: string) => {
      if (closing.value || closeToken.value === token) return
      closeToken.value = token
      closeError.value = ''
    })
  }

  void loadProfiles()
  if (bridgeAvailable) { void recovery.load(); void syncPreferences() }
})
watch(manager, (show) => {
  if (show && bridgeAvailable) void recovery.load()
})
onBeforeUnmount(() => {
  alive = false
  stopCloseListener?.()
  window.removeEventListener('keydown', keydown)
  for (const timer of recoveryTimers.values()) clearTimeout(timer)
})
</script>

<template>
  <div class="app-shell">
    <header class="app-header">
      <a class="brand" href="#" @click.prevent="manager = true"
        ><img src="/favicon.svg" alt="" /><strong>Querylight</strong
        ><span class="brand-caption">SQL, with clarity.</span></a
      >
      <div class="header-actions">
        <template v-if="workspaces.length"
          ><select
            v-model="activeConnection"
            aria-label="Active connection"
            @change="manager = false"
          >
            <option v-for="w in workspaces" :key="w.connection.id" :value="w.connection.id">
              {{ w.connection.name }}
            </option>
          </select></template
        ><button @click="manager = !manager">
          {{ manager && workspace ? 'Back to workspace' : 'Connections' }}
        </button>
      </div>
    </header>

    <main v-if="manager || !workspace" class="connection-manager">
      <aside class="connection-intro">
        <span class="eyebrow">YOUR DATABASE WORKSPACE</span>
        <h1>Less noise.<br /><span>More clarity.</span></h1>
        <p>Connect, explore, and work with your data in one focused place.</p>
        <div v-if="workspaces.length" class="connection-list">
          <h3>Open connections</h3>
          <button
            v-for="w in workspaces"
            :key="w.connection.id"
            @click="selectConnection(w.connection.id)"
          >
            <span class="status-dot" /><span
              ><strong>{{ w.connection.name }}</strong
              ><small>{{ w.connection.address }}</small></span
            ><span>↗</span>
          </button>
        </div>
        <section v-if="recoverableDrafts.length" class="sql-recovery">
          <h3>Recovered SQL</h3>
          <div class="recovery-list">
            <div v-for="draft in recoverableDrafts" :key="draft.id" class="recovery-draft">
              <strong>{{ [draft.address, draft.database, draft.schema].filter(Boolean).join(' / ') }}</strong>
              <code>{{ draft.sql.trim().slice(0, 100) }}</code>
              <small v-if="!recoveryTarget(draft)">Connect to this server and schema to restore.</small>
              <div>
                <button :disabled="openingTab || recoveryBusy || !recoveryTarget(draft)" @click="restoreDraft(draft)">Restore SQL</button>
                <button :disabled="recoveryBusy" @click="requestDiscardDraft(draft)">Discard</button>
              </div>
            </div>
          </div>
        </section>
        <div class="intro-note">
          <span>◇</span>
          <p>Saved passwords use this device’s system password store.</p>
        </div>
      </aside>
      <section class="connection-card">
        <div class="card-heading">
          <span class="eyebrow">CONNECTION MANAGER</span>
          <h2>Make a connection</h2>
          <p>MariaDB, MySQL, and PostgreSQL.</p>
        </div>
        <div class="preset-row">
          <span>Local test databases</span
          ><button :disabled="connectionBusy" @click="preset('mariadb')">MariaDB :13306</button
          ><button :disabled="connectionBusy" @click="preset('mysql')">MySQL :13307</button>
          <button :disabled="connectionBusy" @click="preset('postgresql')">PostgreSQL :15432</button>
        </div>
        <div class="profile-picker">
          <label>
            Saved connection
            <select :value="profileID" :disabled="connectionBusy || profilesLoading"
              @change="selectProfile(($event.target as HTMLSelectElement).value)">
              <option value="">{{ profilesLoading ? 'Loading saved connections…' : 'New connection' }}</option>
              <option v-for="profile in profiles" :key="profile.id" :value="profile.id">{{ profile.connection.name }}</option>
            </select>
          </label>
          <button :disabled="connectionBusy || profilesLoading || !bridgeAvailable" @click="importProfile">Import…</button>
        </div>
        <p v-if="profilesError" class="banner error" role="alert">
          {{ profilesError }} <button :disabled="profilesLoading" @click="loadProfiles">Reload</button>
        </p>
        <form ref="connectionForm" @submit.prevent="connect(false)">
          <fieldset :disabled="connectionBusy">
            <label>Database engine
              <select :value="form.engine" @change="changeEngine">
                <option value="mysql">MariaDB / MySQL</option>
                <option value="postgresql">PostgreSQL</option>
              </select>
            </label>
            <label
              >Connection name
              <input
                v-model="form.name"
                maxlength="100"
                placeholder="e.g. Development"
                autocomplete="off"
            /></label>
            <div class="form-row host-row">
              <label
                >Host
                <input v-model="form.host" required maxlength="255" autocomplete="off" /></label
              ><label
                >Port <input v-model.number="form.port" required type="number" min="1" max="65535"
              /></label>
            </div>
            <div class="form-row">
              <label
                >Username
                <input v-model="form.user" required maxlength="256" autocomplete="off" /></label
              ><label
                >Password
                <input v-model="form.password" type="password" maxlength="4096" autocomplete="off"
                  :placeholder="useSavedPassword ? 'Saved password' : undefined"
              /></label>
            </div>
            <label
              >{{ form.engine === 'postgresql' ? 'Database name' : 'Default database' }}
              <span v-if="form.engine !== 'postgresql'" class="optional">optional</span
              ><input
                v-model="form.database"
                :required="form.engine === 'postgresql'"
                maxlength="256"
                :placeholder="form.engine === 'postgresql' ? 'e.g. postgres' : 'Choose after connecting'"
                autocomplete="off"
            /></label>
            <label class="checkbox-label"
              ><input v-model="form.tls" type="checkbox" /><span
                >Use verified TLS
                <small>Requires a server certificate trusted by this device.</small></span
              ></label
            >
            <label class="checkbox-label">
              <input v-model="rememberPassword" type="checkbox" />
              <span>Remember password <small>Used when you save the connection.</small></span>
            </label>
          </fieldset>
          <p v-if="!bridgeAvailable" class="banner error" role="alert">
            Open Querylight with wails dev or the desktop executable to connect.
          </p>
          <p v-if="connectionError" class="banner error" role="alert">{{ connectionError }}</p>
          <p v-if="connectionSuccess" class="banner success" role="status">
            {{ connectionSuccess }}
          </p>
          <div class="profile-actions">
            <button type="button" :disabled="connectionBusy || profilesLoading || !bridgeAvailable" @click="saveProfile">Save Connection</button>
            <button v-if="savedProfile" type="button" :disabled="connectionBusy || !matchesSavedProfile" @click="exportProfile">Export…</button>
            <button v-if="savedProfile" type="button" :disabled="connectionBusy" @click="requestDeleteProfile">Delete Saved Connection</button>
          </div>
          <div class="form-actions">
            <button
              type="button"
              :disabled="connectionBusy || !bridgeAvailable"
              @click="connect(true)"
            >
              {{ connectionBusy ? 'Connecting…' : 'Test Connection' }}</button
            ><button class="primary" type="submit" :disabled="connectionBusy || !bridgeAvailable">
              {{ connectionBusy ? 'Please wait…' : 'Connect →' }}
            </button>
          </div>
        </form>
      </section>
    </main>

    <main v-else class="workspace">
      <aside class="explorer">
        <div class="explorer-heading">
          <span class="eyebrow">EXPLORER</span
          ><button
            class="icon-button"
            aria-label="Refresh schemas and tables"
            :disabled="workspace.metadataBusy"
            @click="loadSchemas(workspace)"
          >
            ↻
          </button>
        </div>
        <div class="create-actions">
          <button :disabled="workspace.metadataBusy || disconnecting" @click="databaseWorkspace = workspace">New database</button>
          <button v-if="workspace.connection.engine === 'postgresql'" :disabled="workspace.metadataBusy || disconnecting" @click="creating = { workspace, kind: 'schema' }">New schema</button>
          <button :disabled="workspace.metadataBusy || disconnecting || !workspace.schema" @click="creating = { workspace, kind: 'table' }">New table</button>
          <button :disabled="disconnecting" @click="accessWorkspace = workspace">Permissions</button>
        </div>
        <label class="schema-select"
          >{{ workspace.connection.engine === 'postgresql' ? 'Schema' : 'Database' }}<select
            v-model="workspace.schema"
            :disabled="workspace.metadataBusy"
            @change="loadTables(workspace)"
          >
            <option v-for="schema in workspace.schemas" :key="schema">{{ schema }}</option>
          </select></label
        >
        <input
          v-model="workspace.search"
          class="object-search"
          aria-label="Search tables"
          placeholder="Search tables…"
        />
        <div class="object-heading">
          <span>TABLES & VIEWS</span><span>{{ filteredTables.length }}</span>
        </div>
        <div class="table-list">
          <p v-if="workspace.metadataBusy" class="sidebar-note" role="status">Loading objects…</p>
          <p v-else-if="!filteredTables.length" class="sidebar-note">
            {{ workspace.search ? 'No matching objects.' : 'No tables available.' }}
          </p>
          <button
            v-for="table in filteredTables"
            :key="table.name"
            :class="{
              active: activeTab?.table === table.name && activeTab.schema === workspace.schema,
            }"
            @click="openTable(table)"
          >
            <span class="table-glyph">{{ table.type === 'VIEW' ? '◈' : '▦' }}</span
            ><span>{{ table.name }}</span>
          </button>
        </div>
        <div class="explorer-footer">
          <strong>{{ workspace.connection.name }}</strong
          ><small>{{ workspace.connection.address }}</small
          ><button :disabled="disconnecting || workspace.tabs.some((tab) => tab.applying)" @click="requestDisconnect(workspace)">
            Disconnect
          </button>
        </div>
      </aside>
      <section class="work-area">
        <div v-if="workspace.error" class="banner error workspace-error" role="alert">
          {{ workspace.error
          }}<button aria-label="Dismiss error" @click="workspace.error = ''">×</button>
        </div>
        <div class="tab-bar" role="tablist" aria-label="Workspace tabs">
          <div
            v-for="tab in workspace.tabs"
            :key="tab.id"
            class="tab"
            :class="{ active: tab.id === workspace.activeTab }"
          >
            <button
              role="tab"
              :aria-selected="tab.id === workspace.activeTab"
              :title="`${tab.schema || 'No default database'} · ${tab.title}`"
              @click="workspace.activeTab = tab.id"
            >
              <span>{{ tab.kind === 'sql' ? '⌘' : '▦' }}</span
              >{{ tab.title }}<span v-if="pendingDraftRows(tab)"> · {{ pendingDraftRows(tab) }} pending</span><span v-if="tab.busy" class="running-dot" /></button
            ><button
              class="tab-close"
              :aria-label="`Close ${tab.title}`"
              @click="requestClose(workspace, tab)"
            >
              ×
            </button>
          </div>
          <button
            class="new-tab"
            :disabled="openingTab"
            aria-label="New SQL editor"
            @click="newSQL()"
          >
            ＋ SQL
          </button>
        </div>
        <template v-if="activeTab"
          ><div class="context-bar">
            <span
              >{{ workspace.connection.name }}<template v-if="workspace.connection.engine === 'postgresql'">
                <span class="breadcrumb"> / </span>{{ workspace.connection.database }}
              </template><span class="breadcrumb"> / </span
              >{{ activeTab.schema || (workspace.connection.engine === 'postgresql' ? 'Default search path' : 'No default database')
              }}<span v-if="activeTab.table"
                ><span class="breadcrumb"> / </span>{{ activeTab.table }}</span
              ></span
            ><span class="context-hint">{{
              activeTab.kind === 'sql' ? 'DEDICATED SQL SESSION'
                : (activeTab.result?.table?.editCandidate || activeTab.result?.table?.insertCandidate || activeTab.result?.table?.deleteCandidate) ? ((activeTab.result?.table?.insertCandidate || activeTab.result?.table?.deleteCandidate) ? 'TABLE DRAFTS' : 'TEXT DRAFTS') : 'READ-ONLY PREVIEW'
            }}</span>
          </div>
          <template v-if="activeTab.kind === 'sql'"
            ><div class="editor-toolbar">
              <span>SQL editor</span>
              <div>
                <button aria-haspopup="dialog" @click="showHistory(workspace)">History</button>
                <button aria-haspopup="dialog" @click="showSavedQueries(workspace)">Saved queries</button>
                <button :aria-expanded="Boolean(workspace.sqlSettingsOpen)" @click="workspace.sqlSettingsOpen = !workspace.sqlSettingsOpen">SQL settings</button>
                <label class="mode-label"
                  >Run as
                  <select
                    v-model="activeTab.mode" @change="scheduleCheckpoint(workspace, activeTab)"
                    :disabled="activeTab.busy || activeTab.closing || disconnecting"
                    title="Rows returns a result grid; Statement reports affected rows. Both can modify data."
                  >
                    <option value="rows">Rows</option>
                    <option value="statement">Statement</option>
                  </select></label
                ><button
                  v-if="activeTab.busy"
                  :disabled="!activeTab.operation"
                  @click="cancel(activeTab)"
                >
                  Cancel</button
                ><button
                  v-else
                  class="primary"
                  :disabled="activeTab.lost || activeTab.closing || disconnecting || !activeTab.sql.trim()"
                  @click="run(workspace, activeTab)"
                >
                  ▶ Run <kbd>Ctrl ↵</kbd>
                </button>
              </div>
            </div>
            <div class="transaction-toolbar">
              <span role="status">{{ activeTab.lost ? 'Session lost' : activeTab.transactionState === 'failed' ? 'Transaction failed · Rollback required' : activeTab.transactionState === 'unknown' ? 'Transaction status unavailable' : activeTab.transactionState === 'open' ? 'Transaction open' : 'No open transaction' }}</span>
              <button :disabled="activeTab.busy || activeTab.lost || activeTab.closing || disconnecting || ['open', 'failed', 'unknown'].includes(activeTab.transactionState ?? '')" @click="runTransaction(workspace, activeTab, 'begin')">Begin</button>
              <button :disabled="activeTab.busy || activeTab.lost || activeTab.closing || disconnecting || activeTab.transactionState !== 'open'" @click="runTransaction(workspace, activeTab, 'commit')">Commit</button>
              <button :disabled="activeTab.busy || activeTab.lost || activeTab.closing || disconnecting || !['open', 'failed'].includes(activeTab.transactionState ?? '')" @click="runTransaction(workspace, activeTab, 'rollback')">Rollback</button>
            </div>
            <p v-if="activeTab.transactionNotice" class="result-notice" role="status">{{ activeTab.transactionNotice }}</p>
            <p v-if="workspace.history?.enabled && workspace.history.notice" class="result-notice">
              Query history saves submitted SQL as plain text on this device, including values typed into queries.
              You can turn it off in <button class="link-button" aria-haspopup="dialog" @click="showHistory(workspace)">History settings</button>.
            </p>
            <p v-if="workspace.historyError && !workspace.historyOpen" class="banner error" role="alert">{{ workspace.historyError }}</p>
            <QueryHistory v-if="workspace.historyOpen" :history="workspace.history"
              :connection-name="workspace.connection.name" :schemas="workspace.schemas"
              :busy="workspace.historyBusy || openingTab" :error="workspace.historyError"
              @change="(enabled) => loadHistory(workspace!, () => db.SetHistoryEnabled(workspace!.connection.id, enabled))"
              @clear="clearHistory(workspace)" @open="(entry) => openHistoryEntry(workspace!, entry)"
              @reload="loadHistory(workspace)" @close="workspace.historyOpen = false" />
            <SavedQueries v-if="workspace.savedQueriesOpen" :queries="workspace.savedQueries"
              :connection-name="workspace.connection.name" :schemas="workspace.schemas" :editor-schema="activeTab.schema"
              :can-save="Boolean(activeTab.sql.trim() && !activeTab.closing)"
              :busy="workspace.savedQueriesBusy || openingTab" :error="workspace.savedQueriesError"
              @save="(name) => saveCurrentQuery(workspace!, activeTab!, name)"
              @rename="(id, name) => loadSavedQueries(workspace!, () => db.RenameSavedQuery(workspace!.connection.id, id, name))"
              @open="(query) => openSavedQuery(workspace!, query)"
              @delete="(query) => deleteSavedQuery(workspace!, query)"
              @reload="loadSavedQueries(workspace)" @close="workspace.savedQueriesOpen = false" />
            <section v-if="workspace.sqlSettingsOpen" class="editor-settings" aria-label="SQL settings">
              <label>
                <input type="checkbox" :checked="Boolean(recoveryEpoch)" :disabled="recoveryBusy" @change="toggleRecovery" />
                Recover unfinished SQL tabs
              </label>
              <p>Stores edited SQL as plain text on this device.</p>
              <label>Default run mode
                <select :value="preferences.sqlMode" :disabled="preferencesBusy" @change="changePreference('sqlMode', $event)">
                  <option value="rows">Rows</option><option value="statement">Statement</option>
                </select>
              </label>
              <label>Rows per new table preview page
                <select :value="preferences.pageSize" :disabled="preferencesBusy" @change="changePreference('pageSize', $event)">
                  <option :value="100">100</option><option :value="250">250</option><option :value="500">500</option>
                </select>
              </label>
              <p v-if="preferencesError" role="alert">{{ preferencesError }}</p>
              <p v-if="recoveryError" role="alert">{{ recoveryError }}
                <button :disabled="recoveryBusy" @click="recovery.load()">Reload</button>
                <button v-if="!recoveryEpoch" :disabled="recoveryBusy" @click="changeRecovery(false)">Clear saved copies</button>
              </p>
            </section>
            <p v-if="recoveryEpoch && activeTab.recoveryStatus" class="result-notice" role="status">{{ activeTab.recoveryStatus }}</p>
            <div class="editor-pane">
              <SqlEditor
                :key="activeTab.id"
                :model-value="activeTab.sql"
                :engine="workspace.connection.engine"
                :read-only="disconnecting || Boolean(activeTab.closing)"
                @update:model-value="editSQL(workspace!, activeTab!, $event)"
                @run="run(workspace!, activeTab!)"
              />
            </div>
          </template>
          <div v-else class="table-view-switch" aria-label="Table view">
            <button :aria-pressed="activeTab.tableView !== 'structure'" @click="activeTab.tableView = 'data'">Data</button>
            <button :aria-pressed="activeTab.tableView === 'structure'" @click="activeTab.tableView = 'structure'">Structure</button>
          </div>
          <TableStructure v-if="activeTab.kind === 'table' && activeTab.tableView === 'structure' && activeTab.table"
            :key="`${activeTab.id}-${activeTab.table}`" :connection-i-d="workspace.connection.id" :engine="workspace.connection.engine ?? 'mysql'"
            :schema="activeTab.schema" :table="activeTab.table" :editable="activeTab.tableType === 'BASE TABLE'"
            :blocked="activeTab.busy || disconnecting || Boolean(pendingDraftRows(activeTab))"
            @changed="refreshAfterDesign(workspace, activeTab)" @rename="renaming = { workspace, tab: activeTab }"
            @drop="dropping = { workspace, tab: activeTab }" />
          <template v-else>
          <div v-if="activeTab.kind === 'table'" class="table-toolbar">
            <strong>{{ activeTab.title }}</strong
            ><span>{{ (activeTab.result?.table?.editCandidate || activeTab.result?.table?.insertCandidate || activeTab.result?.table?.deleteCandidate) ? ((activeTab.result?.table?.insertCandidate || activeTab.result?.table?.deleteCandidate) ? 'Queue changes, then apply them together.' : 'Queue text changes, then apply them together.') : activeTab.result?.table?.readOnlyReason || 'Read-only preview · checking table metadata.' }}</span
            ><button v-if="activeTab.result?.table?.insertCandidate" :disabled="!activeTab.inspectionReady || activeTab.busy || activeTab.error?.outcomeUnknown"
              @click="addingRow = activeTab">Add row</button
            ><button v-if="activeTab.result?.table?.insertCandidate"
              :disabled="!activeTab.inspectionReady || activeTab.busy || Boolean(pendingDraftRows(activeTab)) || activeTab.error?.outcomeUnknown"
              @click="importing = { workspace, tab: activeTab }">Import CSV</button
            ><button v-if="activeTab.result"
              :aria-expanded="Boolean(activeTab.filtersOpen)" :disabled="activeTab.busy"
              @click="activeTab.filtersOpen = !activeTab.filtersOpen">
              Filters<span v-if="activeTab.preview?.filters.length"> · {{ activeTab.preview.filters.length }}</span>
            </button><button
              v-if="activeTab.busy && !activeTab.applying"
              :disabled="!activeTab.operation"
              @click="cancel(activeTab)"
            >
              Cancel</button
            ><button v-else :disabled="activeTab.applying" @click="refreshTable(workspace, activeTab)">↻ Refresh</button>
          </div>
          <TablePreviewFilters v-if="activeTab.kind === 'table' && activeTab.filtersOpen && activeTab.result"
            :columns="activeTab.result.columns" :filters="activeTab.preview?.filters ?? []" :busy="activeTab.busy || Boolean(pendingDraftRows(activeTab))"
            @change="(filters) => changePreviewFilters(workspace!, activeTab!, filters)" />
          <div class="results-header">
            <strong>{{ activeTab.kind === 'table' ? 'Data' : 'Results' }}</strong
            ><span v-if="activeTab.applying" role="status">Applying changes…</span
            ><span v-else-if="activeTab.busy" role="status">Running… · 30-second timeout</span
            ><span v-else-if="activeTab.result"
              >{{
                activeTab.result.affectedRows !== ''
                  ? `${activeTab.result.affectedRows} affected`
                  : `${activeTab.result.rows.length} rows fetched`
              }}
              · {{ activeTab.result.elapsedMS }} ms</span
            ><span v-else>Ready when you are</span
            ><span v-if="activeTab.result?.truncated" class="limit-badge"
              >Result limit reached</span
            >
          </div>
          <p v-if="activeTab.applyNotice" class="result-notice" role="status">{{ activeTab.applyNotice }}</p>
          <p v-if="activeTab.error" class="banner error" role="alert">
            {{ activeTab.error.message
            }}<button v-if="activeTab.lost" @click="newSQL()">New SQL session</button>
          </p>
          <p
            v-if="activeTab.result?.notice"
            class="result-notice"
          >
            {{ activeTab.result.notice }}
          </p>
          <div v-if="activeTab.kind === 'table' && (activeTab.result?.nextOffset || activeTab.previousOffsets?.length)" class="preview-pagination">
            <button :disabled="!activeTab.previousOffsets?.length || activeTab.busy || Boolean(pendingDraftRows(activeTab))" @click="pagePreview(workspace, activeTab, false)">Previous</button>
            <span>Page {{ (activeTab.previousOffsets?.length ?? 0) + 1 }}</span>
            <button :disabled="!activeTab.result?.nextOffset || activeTab.busy || Boolean(pendingDraftRows(activeTab))" @click="pagePreview(workspace, activeTab, true)">Next</button>
          </div>
          <ResultsGrid
            v-if="activeTab.result"
            :key="activeTab.kind === 'table'
              ? activeTab.id : `${activeTab.id}-${activeTab.generation}`"
            :result="activeTab.result"
            :drafts="activeTab.drafts" :deletes="activeTab.deletes" @delete-row="(row) => queueDelete(activeTab!, row)"
            :draft-disabled="activeTab.busy || !activeTab.inspectionReady || Boolean(activeTab.error?.outcomeUnknown)"
            :sortable="activeTab.kind === 'table'"
            :sort-column="activeTab.preview?.sortColumn" :sort-direction="activeTab.preview?.sortDirection"
            :sort-disabled="activeTab.busy || Boolean(pendingDraftRows(activeTab))"
            @sort="(column) => changePreviewSort(workspace!, activeTab!, column)"
            @draft="(row, col, text, isNull) => queueDraft(workspace!, activeTab!, row, col, text, isNull)"
          />
          <div v-else class="empty-state">
            <span class="empty-symbol">{{
              activeTab.busy ? '◌' : activeTab.error ? '!' : '⌘'
            }}</span>
            <h3>
              {{
                activeTab.busy
                  ? 'Working on your query'
                  : activeTab.error
                    ? 'The operation did not complete'
                    : 'A little SQL. A clear answer.'
              }}
            </h3>
            <p>
              {{
                activeTab.busy
                  ? 'You can keep editing or switch tabs while the server works.'
                  : activeTab.error
                    ? 'Your SQL text is still here. Review the message above.'
                    : 'Run a statement to see results here. Rows and Statement modes can both change data.'
              }}
            </p>
          </div>
          <div v-if="activeTab.kind === 'table' && pendingDraftRows(activeTab)" class="draft-bar">
            <span role="status">{{ pendingDraftRows(activeTab) }} pending rows · {{ Object.keys(activeTab.drafts).length }} changed cells</span>
            <button :disabled="activeTab.busy" @click="reviewing = activeTab">Review Changes</button>
            <button :disabled="activeTab.busy || activeTab.error?.outcomeUnknown" @click="discardDrafts(activeTab)">Discard Changes</button>
            <small>Apply or discard drafts before changing the preview.</small>
            <button class="primary" :disabled="!canApply(activeTab)" @click="applyDrafts(workspace, activeTab)">Apply Changes</button>
          </div>
          </template>
        </template>
        <div v-else class="empty-state">
          <span class="empty-symbol">▦</span>
          <h2>Your database, in focus.</h2>
          <p>Open a table from the explorer or start a SQL query.</p>
          <button class="primary" :disabled="openingTab" @click="newSQL()">New SQL editor</button>
        </div>
      </section>
    </main>
    <footer class="status-bar">
      <span
        ><span class="status-dot" :class="{ offline: !workspace }" />{{
          workspace ? `Connected · ${workspace.connection.version}` : 'Not connected'
        }}</span
      ><span v-if="workspace"
        >{{ workspace.connection.tls ? 'Verified TLS' : 'TLS disabled'
        }}<span class="status-separator">·</span>500 rows / 5 MiB per result</span
      ><span v-else>MariaDB · MySQL · PostgreSQL</span>
    </footer>
    <ConfirmDialog
      v-if="confirm"
      :title="confirm.title"
      :body="confirm.body"
      :accept-label="confirm.acceptLabel"
      :destructive="confirm.destructive"
      @cancel="confirm = undefined"
      @accept="acceptConfirm"
    />
    <AccessManager v-if="accessWorkspace" :connection-i-d="accessWorkspace.connection.id" :engine="accessWorkspace.connection.engine ?? 'mysql'"
      :connection-name="accessWorkspace.connection.name" :address="accessWorkspace.connection.address" :version="accessWorkspace.connection.version"
      :database="accessWorkspace.connection.database" :schema="accessWorkspace.schema" @close="accessWorkspace = undefined" />
    <DropTable v-if="dropping?.tab.table" :connectionID="dropping.workspace.connection.id" :engine="dropping.workspace.connection.engine ?? 'mysql'" :schema="dropping.tab.schema" :table="dropping.tab.table"
      @close="dropping = undefined" @dropped="completeDrop" @uncertain="checkDropOutcome" />
    <RenameTable v-if="renaming && renaming.tab.table" :connectionID="renaming.workspace.connection.id" :engine="renaming.workspace.connection.engine ?? 'mysql'" :schema="renaming.tab.schema" :table="renaming.tab.table"
      @close="renaming = undefined" @renamed="completeRename" @uncertain="checkRenameOutcome" />
    <CreateObject v-if="creating" :connectionID="creating.workspace.connection.id" :engine="creating.workspace.connection.engine ?? 'mysql'" :database="creating.workspace.connection.database" :schema="creating.workspace.schema" :kind="creating.kind" @close="creating = undefined" @created="createdObject" />
    <CreateDatabase v-if="databaseWorkspace" :connection="databaseWorkspace.connection" @close="databaseWorkspace = undefined" @created="databaseCreated" @connect="setupDatabaseConnection" />
    <CSVImport v-if="importing?.tab.result?.table && importing.tab.table" :inspection-i-d="importing.tab.operation"
      :schema="importing.tab.schema" :table="importing.tab.table" :metadata="importing.tab.result.table"
      @close="importing = undefined" @imported="completeCSVImport" @uncertain="checkCSVOutcome" />
    <InsertRow v-if="addingRow?.result?.table" :table="addingRow.result.table" @close="addingRow = undefined" @queue="queueInsert" />
    <DraftReview v-if="reviewing?.result" :drafts="reviewing.drafts" :inserts="reviewing.inserts" :deletes="reviewing.deletes" :result="reviewing.result" @close="reviewing = undefined" />
    <ConfirmDialog v-if="closeToken" title="Close Querylight?"
      :body="recoveryEpoch
        ? 'Closing discards table drafts and cancels running work. Edited SQL is saved for recovery before exiting. Open transactions are closed; a running write may already have executed.'
        : 'Closing discards in-memory SQL text and table drafts, cancels running work, and closes sessions and open transactions. A running write may already have executed.'"
      accept-label="Discard and close" :busy="closing" :error="closeError" @cancel="keepWorking" @accept="closeApplication" />
  </div>
</template>

<style scoped>
.table-view-switch { display: flex; gap: 6px; padding: 8px 16px; border-bottom: 1px solid var(--line); }
.table-view-switch [aria-pressed=true] { color: var(--accent); border-color: currentColor; }
.preview-pagination, .transaction-toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 8px 16px; border-bottom: 1px solid var(--line); }
.create-actions { display: flex; flex-wrap: wrap; gap: 6px; padding-bottom: 10px; }
.sql-recovery { margin-top: 16px; }
.editor-settings { padding: 12px 16px; background: var(--panel); border-bottom: 1px solid var(--line); }
.editor-settings label { display: flex; align-items: center; gap: 8px; }
.editor-settings p { margin: 6px 0 10px; font-size: 13px; }
.link-button { border: 0; background: none; color: var(--mint); padding: 0; text-decoration: underline; }
.recovery-list { max-height: 240px; overflow-y: auto; }
.recovery-draft { display: grid; gap: 6px; margin-top: 10px; }
.recovery-draft code { overflow-wrap: anywhere; white-space: pre-wrap; }
.recovery-draft button + button { margin-left: 6px; }
.profile-picker { display: flex; align-items: end; gap: 10px; margin: 0 0 14px; }
.profile-picker label { flex: 1; min-width: 0; display: grid; gap: 6px; }
.profile-picker select { width: 100%; }
.profile-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
.draft-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 16px; border-top: 1px solid var(--line); background: var(--panel); }
.draft-bar span { flex: 1; font-size: 12px; }
</style>
