<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { application } from '../../wailsjs/go/models'
import { checked, db, message } from '../services/database'
import ReviewedChange from './ReviewedChange.vue'
const props = defineProps<{
  connectionID: string
  engine: string
  database: string
  schema: string
  connectionName: string
  address: string
  version: string
}>()
const emit = defineEmits<{ close: [] }>()
const postgres = props.engine === 'postgresql'
const maria = props.version.toLowerCase().includes('mariadb')
const workflow = ref('access')
const action = ref('grant')
const scope = ref(postgres ? 'schema' : 'database')
const role = ref('')
const roleKind = ref('login')
const host = ref('')
const observedHost = ref('')
const hostTouched = ref(false)
const target = ref(props.schema)
const object = ref('')
const selected = ref<string[]>([])
const password = ref('')
const grantedRole = ref('')
const grantedHost = ref('%')
const search = ref('')
const principals = ref<application.AccessPrincipalsReply>()
const searchBusy = ref(false)
const searchError = ref('')
const checkedAccess = ref<application.AccessCheckReply>()
const memberships = ref<application.AccessMembershipsReply>()
const checkError = ref('')
const checking = ref(false)
const success = ref('')
const revisionKey = ref(0)
let alive = true
let targetRevision = 0
let searchRevision = 0
let frozen: application.AccessRequest | undefined
const options = computed(() => {
  if (scope.value === 'schema') return ['USAGE', 'CREATE']
  if (scope.value === 'sequence') return ['USAGE', 'SELECT', 'UPDATE']
  if (postgres && scope.value === 'database') return ['CONNECT', 'CREATE', 'TEMPORARY']
  return [
    'SELECT',
    'INSERT',
    'UPDATE',
    'DELETE',
    'REFERENCES',
    ...(postgres
      ? []
      : ['ALTER', 'DROP', 'INDEX', ...(scope.value === 'database' ? ['CREATE'] : [])]),
  ]
})
const descriptions: Record<string, string> = {
  SELECT: 'Read data',
  INSERT: 'Add rows',
  UPDATE: 'Change rows or sequence values',
  DELETE: 'Remove rows',
  REFERENCES: 'Create foreign key references',
  USAGE: 'Use this schema or sequence',
  CREATE: 'Create objects in this scope',
  CONNECT: 'Connect to this database',
  TEMPORARY: 'Create temporary tables',
  ALTER: 'Change table structure',
  DROP: 'Remove tables',
  INDEX: 'Manage indexes',
}
const recipientReady = computed(() =>
  Boolean(
    role.value.trim() && (postgres || (maria && roleKind.value === 'group') || host.value.trim()),
  ),
)
const targetReady = computed(() =>
  Boolean(
    recipientReady.value &&
    target.value.trim() &&
    (!['table', 'sequence'].includes(scope.value) || object.value.trim()),
  ),
)
const reviewDisabled = computed(
  () =>
    !recipientReady.value ||
    (workflow.value === 'access'
      ? !targetReady.value || !selected.value.length
      : workflow.value === 'create'
        ? action.value === 'create' && !password.value
        : action.value !== 'clear_default_role' &&
          (!grantedRole.value.trim() || (!postgres && !maria && !grantedHost.value.trim()))),
)
const identity = computed(() =>
  postgres || (maria && roleKind.value === 'group') ? role.value : `${role.value}@${host.value}`,
)
const actionLabels: Record<string, string> = {
  grant: 'Grant permissions',
  revoke: 'Revoke permissions',
  create: 'Create login',
  create_role: 'Create group role',
  grant_role: 'Assign role',
  revoke_role: 'Remove role',
  default_role: 'Set default role',
  clear_default_role: 'Clear default roles',
}
const request = () =>
  new application.AccessRequest({
    connectionID: props.connectionID,
    action: action.value,
    role: role.value,
    roleKind: roleKind.value,
    host: host.value,
    scope: scope.value,
    schema: target.value,
    object: object.value,
    privilege: '',
    privileges: options.value.filter((option) => selected.value.includes(option)),
    password: password.value,
    grantedRole: grantedRole.value,
    grantedHost: grantedHost.value,
  })
watch(workflow, (value) => {
  action.value = value === 'access' ? 'grant' : value === 'create' ? 'create' : 'grant_role'
  if (!maria && value !== 'create') roleKind.value = 'login'
  password.value = ''
  success.value = ''
})
watch(action, (value) => {
  if (value === 'create_role') roleKind.value = 'group'
  if (value === 'create') roleKind.value = 'login'
  password.value = ''
})
watch(scope, (value) => {
  target.value = value === 'database' && postgres ? props.database : props.schema
})
watch([role, roleKind, host, scope, target, object, action], () => {
  targetRevision++
  selected.value = []
  checkedAccess.value = undefined
  memberships.value = undefined
  checkError.value = ''
  success.value = ''
})
async function findPrincipals() {
  const revision = ++searchRevision
  searchBusy.value = true
  searchError.value = ''
  try {
    const reply = checked(await db.FindAccessPrincipals(props.connectionID, search.value))
    if (alive && revision === searchRevision) principals.value = reply
  } catch (reason) {
    if (alive && revision === searchRevision) {
      principals.value = undefined
      searchError.value = message(reason)
    }
  } finally {
    if (alive && revision === searchRevision) searchBusy.value = false
  }
}
function choosePrincipal(p: application.AccessPrincipal) {
  role.value = p.name
  host.value = p.host
  hostTouched.value = true
  roleKind.value = p.kind === 'group' ? 'group' : 'login'
}
async function checkAccess() {
  if (
    checking.value ||
    !recipientReady.value ||
    (workflow.value === 'access' && !targetReady.value)
  )
    return
  const revision = targetRevision
  checking.value = true
  checkError.value = ''
  checkedAccess.value = undefined
  memberships.value = undefined
  try {
    if (workflow.value === 'membership') {
      const reply = checked(await db.GetAccessMemberships(request()))
      if (alive && revision === targetRevision) memberships.value = reply
    } else {
      const reply = checked(
        await db.CheckAccess({ ...request(), privileges: options.value, password: '' }),
      )
      if (alive && revision === targetRevision) checkedAccess.value = reply
    }
  } catch (reason) {
    if (alive && revision === targetRevision) checkError.value = message(reason)
  } finally {
    if (alive) checking.value = false
  }
}
async function preview() {
  const snapshot = request()
  const result = checked(await db.PreviewAccess({ ...snapshot, password: '' }))
  frozen = snapshot
  return result
}
function applied() {
  password.value = ''
  frozen = undefined
  selected.value = []
  success.value =
    'Change applied. Refresh current access or memberships to verify the server state.'
  checkedAccess.value = undefined
  memberships.value = undefined
  revisionKey.value++
  void findPrincipals()
}
onMounted(async () => {
  void findPrincipals()
  if (postgres) return
  try {
    const reply = checked(await db.AccountClientHost(props.connectionID))
    if (alive) {
      observedHost.value = reply.host
      if (!hostTouched.value) host.value = reply.host
    }
  } catch {
    /* Manual host entry stays available. */
  }
})
onBeforeUnmount(() => {
  alive = false
  frozen = undefined
  password.value = ''
})
</script>

<template>
  <ReviewedChange
    :key="revisionKey"
    class="access-dialog"
    title="Permissions and accounts"
    :preview="preview"
    :start="() => db.StartAccess(frozen!)"
    :destructive="['revoke', 'revoke_role', 'clear_default_role'].includes(action)"
    :review-disabled="reviewDisabled"
    @applied="applied"
    @close="emit('close')"
  >
    <template #review-context>
      <div class="review-context">
        <strong>{{ connectionName }}</strong> · {{ address }}<br />{{ actionLabels[action] }} →
        <strong>{{ identity }}</strong
        ><br v-if="workflow === 'access'" /><span v-if="workflow === 'access'"
          >{{ scope }}: {{ target
          }}{{ object && ['table', 'sequence'].includes(scope) ? ` / ${object}` : '' }}</span
        >
      </div>
      <p v-if="workflow === 'membership'">
        Membership can grant access to every object available to that role. Access may change
        immediately; Querylight does not switch an editor's current role.
      </p>
      <p v-if="action === 'default_role'">
        This replaces the account's default role selection for future sign-ins. The role must
        already be assigned.
      </p>
    </template>
    <div class="server-context">
      <strong>{{ connectionName }}</strong
      ><span
        >{{ address }} · {{ postgres ? 'PostgreSQL' : maria ? 'MariaDB' : 'MySQL' }} ·
        {{ database }}</span
      >
    </div>
    <nav class="workflow-tabs" aria-label="Permission workflow">
      <button type="button" :aria-pressed="workflow === 'access'" @click="workflow = 'access'">
        Object access
      </button>
      <button
        type="button"
        :aria-pressed="workflow === 'membership'"
        @click="workflow = 'membership'"
      >
        Role membership
      </button>
      <button type="button" :aria-pressed="workflow === 'create'" @click="workflow = 'create'">
        Create account
      </button>
    </nav>
    <p v-if="success" class="success-notice" role="status">{{ success }}</p>
    <details v-if="workflow !== 'create'" class="account-search">
      <summary>Find an existing account or role</summary>
      <div class="search-controls">
        <label
          >Find account or role
          <input
            v-model="search"
            maxlength="256"
            placeholder="Search by name…"
            @keydown.enter.prevent="findPrincipals" /></label
        ><button type="button" :disabled="searchBusy" @click="findPrincipals">
          {{ searchBusy ? 'Searching…' : 'Find accounts' }}
        </button>
      </div>
      <div v-if="principals?.principals.length" class="account-results">
        <button
          v-for="p in principals.principals"
          :key="`${p.name}:${p.host}`"
          type="button"
          @click="choosePrincipal(p)"
        >
          {{ p.name }}<span v-if="p.host">@{{ p.host }}</span
          ><small>{{
            p.kind === 'account' ? 'Account / role' : p.kind === 'group' ? 'Group role' : 'Login'
          }}</small>
        </button>
      </div>
      <small v-if="principals?.truncated">Showing the first 100 matches. Narrow your search.</small>
      <small v-else-if="principals && !principals.principals.length"
        >No matching accounts are visible. You can enter an identity below.</small
      >
      <p v-if="searchError" class="inline-error" role="alert">
        Account directory unavailable: {{ searchError }} You can still enter the exact identity
        below.
      </p>
    </details>
    <section class="permission-section who-section" aria-label="Account identity">
      <h3>{{ workflow === 'create' ? '1. Create an identity' : '1. Choose who' }}</h3>
      <label v-if="workflow === 'create'"
        >Action
        <select v-model="action">
          <option value="create">Create login</option>
          <option value="create_role">Create group role (no login)</option>
        </select></label
      >
      <label v-else-if="maria"
        >Identity type
        <select v-model="roleKind">
          <option value="login">Login account</option>
          <option value="group">Group role</option>
        </select></label
      >
      <div class="identity-fields">
        <label
          >{{ postgres ? 'Role name' : 'Account name' }}
          <input v-model="role" required autocomplete="off"
        /></label>
        <label v-if="!postgres && !(maria && roleKind === 'group')"
          >Account host <input v-model="host" required @input="hostTouched = true"
        /></label>
      </div>
      <p v-if="!postgres && !(maria && roleKind === 'group')" class="help">
        Name and host together identify the account.
        {{
          observedHost
            ? `This connection reaches the server from ${observedHost}.`
            : 'Enter the permitted client host as seen by the database.'
        }}
        A % host is a wildcard, not a single computer.
      </p>
      <label v-if="action === 'create'"
        >Password <input v-model="password" type="password" autocomplete="new-password" required
      /></label>
      <p v-if="workflow === 'create'" class="help">
        {{
          action === 'create_role'
            ? 'A group role holds permissions for members and cannot sign in directly.'
            : 'Creates a login without granting object access. Grant permissions or assign a group role afterward. Passwords are hidden in SQL review.'
        }}
      </p>
    </section>
    <template v-if="workflow === 'access'">
      <section class="permission-section where-section">
        <h3>2. Choose where</h3>
        <label
          >Scope
          <select v-model="scope">
            <option value="database">Database</option>
            <option v-if="postgres" value="schema">Schema</option>
            <option value="table">Table</option>
            <option v-if="postgres" value="sequence">Sequence</option>
          </select></label
        >
        <div class="identity-fields">
          <label
            >{{ scope === 'database' || !postgres ? 'Database name' : 'Schema name' }}
            <input v-model="target" required /></label
          ><label v-if="['table', 'sequence'].includes(scope)"
            >Object name <input v-model="object" required
          /></label>
        </div>
        <aside class="guidance" v-if="postgres">
          {{
            scope === 'database'
              ? 'CONNECT permits sign-in to this database; CREATE permits new schemas. Neither grants access to tables or PostgreSQL CREATEDB authority.'
              : scope === 'schema'
                ? 'USAGE permits looking up objects in this schema. Table and sequence permissions are granted separately.'
                : scope === 'sequence'
                  ? 'Choose a sequence name, not its table name. SERIAL-backed inserts may need sequence USAGE as well as table INSERT.'
                  : 'Table grants control data access. Renaming and structural changes require ownership rights and applicable schema permissions.'
          }}
        </aside>
        <aside class="guidance" v-else>
          Database scope covers objects in this database, including future tables. Table scope
          targets one table. MariaDB/MySQL do not use PostgreSQL-style table ownership.
        </aside>
      </section>
      <section class="permission-section">
        <h3>3. Review access and choose changes</h3>
        <button type="button" :disabled="checking || !targetReady" @click="checkAccess">
          {{ checking ? 'Checking…' : 'Check current access' }}
        </button>
        <div v-if="checkedAccess?.owner" class="owner-details">
          <strong>Owner: {{ checkedAccess.owner }}</strong>
          <p>
            {{
              checkedAccess.ownerAccess
                ? 'This role has ownership rights through its identity, inherited ownership role, or superuser status. Other requirements still apply.'
                : 'This role does not currently inherit ownership rights. SELECT, INSERT, and UPDATE grants do not allow table renaming or structural changes.'
            }}
          </p>
        </div>
        <p v-if="checkedAccess" class="help">
          {{
            checkedAccess.direct
              ? 'Visible direct grants only. Active/default roles, wildcard grants, partial revokes, and catalog visibility can affect actual access; a missing entry is not proof of denial.'
              : 'Effective privilege checks include inherited access, PUBLIC, ownership and superuser rights. Revoking a direct grant may leave access from another source.'
          }}
        </p>
        <label
          >Action
          <select v-model="action">
            <option value="grant">Grant permissions</option>
            <option value="revoke">Revoke permissions</option>
          </select></label
        >
        <fieldset class="privilege-picker">
          <legend>Privileges to {{ action }}</legend>
          <div class="privilege-grid">
            <label v-for="choice in options" :key="choice" class="privilege-option"
              ><input v-model="selected" type="checkbox" :value="choice" /><span
                ><strong>{{ choice }}</strong
                ><small>{{ descriptions[choice] }}</small
                ><small v-if="checkedAccess" class="access-status">{{
                  checkedAccess.granted.includes(choice)
                    ? checkedAccess.direct
                      ? 'Direct grant found'
                      : 'Has effective access'
                    : checkedAccess.direct
                      ? 'No visible direct grant'
                      : 'No effective privilege'
                }}</small></span
              ></label
            >
          </div>
          <div class="privilege-actions">
            <span>{{ selected.length }} selected</span
            ><button type="button" :disabled="!selected.length" @click="selected = []">
              Clear selection
            </button>
          </div>
        </fieldset>
      </section>
    </template>
    <section v-else-if="workflow === 'membership'" class="permission-section">
      <h3>2. Manage assigned roles</h3>
      <p class="help">
        {{
          postgres
            ? 'Membership grants the group role to this identity. Inheritance and SET ROLE follow server defaults; no ADMIN OPTION is added.'
            : maria
              ? 'Assigned roles need activation. Choose a default role separately for future sign-ins; MariaDB permits one default role per login.'
              : 'Roles are accounts identified by name and host. Assignment and default activation are separate changes. MySQL does not reliably distinguish roles from other locked accounts in its account directory.'
        }}
      </p>
      <button type="button" :disabled="checking || !recipientReady" @click="checkAccess">
        {{ checking ? 'Checking…' : 'Check memberships' }}
      </button>
      <template v-if="memberships">
        <p v-if="!memberships.memberships.length" role="status">
          No direct memberships found. Indirect or mandatory roles may still provide access.
        </p>
        <ul class="memberships" v-else>
          <li v-for="m in memberships.memberships" :key="`${m.name}:${m.host}`">
            <strong>{{ m.name }}{{ m.host ? `@${m.host}` : '' }}</strong
            ><span
              >{{ m.admin ? 'Can delegate membership' : 'No admin option'
              }}{{
                postgres
                  ? ` · Inherit: ${m.inherit ? 'yes' : 'no'} · SET ROLE: ${m.setRole ? 'yes' : 'no'}`
                  : m.default
                    ? ' · Default role'
                    : ' · Not a default role'
              }}</span
            >
          </li>
        </ul>
        <p v-if="memberships.truncated">
          First 100 direct memberships shown; this is not a complete inventory.
        </p>
      </template>
      <label
        >Action
        <select v-model="action">
          <option value="grant_role">Assign role</option>
          <option value="revoke_role">Remove role</option>
          <option v-if="!postgres && roleKind !== 'group'" value="default_role">
            Set default role
          </option>
          <option v-if="!postgres && roleKind !== 'group'" value="clear_default_role">
            Clear default roles
          </option>
        </select></label
      >
      <div v-if="action !== 'clear_default_role'" class="identity-fields">
        <label>Group role to assign or remove <input v-model="grantedRole" required /></label
        ><label v-if="!postgres && !maria"
          >Group role host <input v-model="grantedHost" required
        /></label>
      </div>
      <aside v-if="action === 'default_role' || action === 'clear_default_role'" class="guidance">
        This replaces the default role selection for future sign-ins. Existing sessions are
        unchanged. Review current memberships first.
      </aside>
    </section>
    <p v-if="checkError" class="inline-error" role="alert">
      {{ checkError }} Access could not be verified.
    </p>
    <p class="review-help">
      Changes run only after SQL review and Apply change. The server enforces your connected
      account's authority.
    </p>
  </ReviewedChange>
</template>

<style scoped>
.access-dialog {
  width: min(820px, 94vw);
}
.access-dialog :deep(h2) {
  position: sticky;
  top: -26px;
  z-index: 2;
  margin: -26px -26px 16px;
  padding: 20px 26px;
  background: var(--panel);
  border-bottom: 1px solid var(--line);
}
.access-dialog :deep(footer) {
  position: sticky;
  bottom: -26px;
  z-index: 2;
  margin: 16px -26px -26px;
  padding: 14px 26px;
  background: var(--panel);
  border-top: 1px solid var(--line);
}
@media (min-width: 800px) {
  .access-dialog :deep(form > fieldset) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
  }
  .access-dialog :deep(form > fieldset) > * {
    grid-column: 1 / -1;
  }
  .access-dialog :deep(form > fieldset) > .who-section,
  .access-dialog :deep(form > fieldset) > .where-section {
    grid-column: auto;
  }
}
.server-context,
.review-context {
  padding: 12px 14px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 7px;
  overflow-wrap: anywhere;
}
.server-context {
  display: grid;
  gap: 5px;
}
.server-context span,
.help,
small,
.memberships span {
  color: var(--muted);
  font-size: 12px;
}
.workflow-tabs {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.workflow-tabs button[aria-pressed='true'] {
  border-color: var(--mint);
  color: var(--mint);
  background: #62e4c310;
}
.permission-section {
  display: grid;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: 8px;
}
.permission-section h3 {
  font-size: 15px;
  margin: 0;
}
.identity-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 12px;
}
.identity-fields input {
  min-width: 0;
  width: 100%;
}
.search-controls {
  display: flex;
  gap: 8px;
  align-items: end;
}
.search-controls label {
  flex: 1;
}
.account-results {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-height: 100px;
  overflow: auto;
  margin-top: 8px;
}
.account-results button {
  text-align: left;
}
.account-results small {
  display: block;
}
.account-search summary {
  cursor: pointer;
  color: var(--mint);
  padding: 4px 0;
}
.account-search[open] summary {
  margin-bottom: 10px;
}
.guidance,
.owner-details {
  border-left: 3px solid var(--amber);
  padding: 10px 12px;
  background: #f2cc8f08;
  font-size: 13px;
  line-height: 1.6;
}
.owner-details p,
.help {
  margin: 0;
}
.owner-details p {
  margin-top: 6px;
}
.privilege-picker {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 12px;
}
.privilege-picker legend {
  padding: 0 6px;
}
.privilege-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px;
}
.privilege-picker .privilege-option {
  display: flex;
  gap: 8px;
  align-items: start;
  padding: 10px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 6px;
}
.privilege-option input {
  margin-top: 3px;
}
.privilege-option span {
  display: grid;
  gap: 4px;
}
.privilege-option:has(input:checked) {
  border-color: var(--mint);
}
.privilege-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 12px;
  font-size: 13px;
}
.access-status {
  color: #dbe5ef;
}
.memberships {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 8px;
}
.memberships li {
  display: grid;
  gap: 4px;
  border-bottom: 1px solid var(--line);
  padding: 8px 0;
}
.inline-error {
  border-left: 3px solid #df8585;
  padding: 10px;
  color: #ffb4b4;
}
.success-notice {
  border-left: 3px solid var(--mint);
  padding: 10px;
}
.review-help {
  margin: 0;
}
</style>
