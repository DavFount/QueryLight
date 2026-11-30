<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { application } from '../../wailsjs/go/models'
import { checked, DatabaseError, db, message } from '../services/database'

const props = defineProps<{ connection: application.ConnectionInfo }>()
const emit = defineEmits<{ close: []; created: [name: string]; connect: [name: string] }>()
const dialog = ref<HTMLDialogElement>()
const name = ref('')
const confirmation = ref('')
const pending = ref<{ request: application.CreateDatabaseRequest; sql: string }>()
const busy = ref(false)
const unknown = ref(false)
const created = ref(false)
const error = ref('')
const duplicate = ref(false)
const inspection = ref('')
const operation = ref('')
const postgres = props.connection.engine === 'postgresql'
onMounted(() => dialog.value?.showModal())

async function review() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  duplicate.value = false
  try {
    const request = new application.CreateDatabaseRequest({ connectionID: props.connection.id, name: name.value, confirmation: '' })
    const preview = checked(await db.PreviewCreateDatabase(request))
    pending.value = { request, sql: preview.sql }
    confirmation.value = ''
  } catch (cause) { error.value = message(cause) }
  finally { busy.value = false }
}

async function create() {
  if (busy.value || unknown.value || duplicate.value || created.value || !pending.value || confirmation.value !== pending.value.request.name) return
  busy.value = true
  error.value = ''
  duplicate.value = false
  try {
    operation.value = checked(await db.StartCreateDatabase(new application.CreateDatabaseRequest({ ...pending.value.request, confirmation: confirmation.value }))).id
    for (;;) {
      const result = await db.GetOperation(operation.value)
      if (result.status === 'running') { await new Promise(resolve => setTimeout(resolve, 180)); continue }
      unknown.value = Boolean(result.error?.outcomeUnknown || result.error?.code === 'expired')
      checked(result)
      if (result.status !== 'succeeded') { unknown.value = true; throw new Error('Creation could not be confirmed.') }
      created.value = true
      emit('created', pending.value.request.name)
      return
    }
  } catch (cause) {
    duplicate.value = cause instanceof DatabaseError && cause.details.code === 'exists'
    if (!(cause instanceof DatabaseError)) unknown.value = true
    error.value = unknown.value
      ? 'Database creation could not be confirmed. Check the server before another attempt. This request was not retried.'
      : message(cause)
  } finally {
    if (operation.value) await db.ReleaseOperation(operation.value).catch(() => {})
    operation.value = ''
    busy.value = false
  }
}

async function check() {
  if (!pending.value || busy.value) return
  busy.value = true
  inspection.value = ''
  try {
    const result = checked(await db.CheckDatabase(pending.value.request))
    inspection.value = result.exists
      ? 'A database with this name is present. Inspect it before further changes; this does not prove which request created it.'
      : 'No database with this name is currently visible to this account. Investigate before another explicit attempt.'
  } catch (cause) { inspection.value = message(cause) }
  finally { busy.value = false }
}

async function cancel() {
  try { checked(await db.CancelOperation(operation.value)) }
  catch (cause) { error.value = message(cause) }
}

function editName() {
  pending.value = undefined
  confirmation.value = ''
  error.value = ''
  duplicate.value = false
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog database-dialog" aria-labelledby="database-create-title" @cancel.prevent="!busy && emit('close')">
    <h2 id="database-create-title">Create database</h2>
    <dl class="server-details"><div><dt>Connection</dt><dd>{{ connection.name }}</dd></div><div><dt>Server</dt><dd>{{ connection.address }}</dd></div></dl>
    <aside v-if="!created" class="permission-note">
      <strong>Required permission</strong>
      <p v-if="postgres">Your connected account needs <code>CREATEDB</code> or superuser rights.</p>
      <p v-else>Your connected account needs <code>CREATE</code> permission for this database.</p>
    </aside>
    <template v-if="created && pending">
      <p role="status">Database {{ pending.request.name }} created.</p>
      <p v-if="postgres">Your current workspace remains connected to {{ connection.database }}. Set up a separate connection to use the new database.</p>
      <p v-else>Refresh completes in the explorer; select the new database when ready. Existing tabs keep their database context.</p>
      <footer>
        <button v-if="postgres" @click="emit('connect', pending.request.name)">Set up connection</button>
        <button autofocus @click="emit('close')">Done</button>
      </footer>
    </template>
    <form v-else-if="!pending" @submit.prevent="review">
      <label>Database name <input v-model="name" autofocus required :maxlength="postgres ? 63 : 64" :disabled="busy" autocomplete="off" /></label>
      <p class="field-help">Choose a new database name on this server. You will review the SQL before anything is created.</p>
      <footer><button type="button" :disabled="busy" @click="emit('close')">Cancel</button><button class="primary" :disabled="busy">Review SQL</button></footer>
    </form>
    <template v-else>
      <h3>Review creation</h3>
      <pre>{{ pending.sql }}</pre>
      <p>Uses server defaults{{ postgres ? ' and your connected account as owner' : ' for character set and collation' }}. Creation runs outside SQL editor transactions.</p>
      <label>Type database name to confirm <input v-model="confirmation" :placeholder="pending.request.name" :disabled="busy || unknown || duplicate" aria-describedby="database-confirm-help" autocomplete="off" spellcheck="false" /></label>
      <p id="database-confirm-help" class="field-help"><template v-if="duplicate">Choose another name below to review a new database.</template><template v-else-if="unknown">Confirmation is disabled until you inspect the server.</template><template v-else>Enter <strong class="name-example">{{ pending.request.name }}</strong> exactly to enable Create database.</template></p>
      <div v-if="error" class="error-notice" role="alert">
        <strong>{{ duplicate ? 'Database name already in use' : unknown ? 'Creation status unknown' : 'Database was not created' }}</strong>
        <p>{{ error }}</p>
        <button v-if="duplicate" @click="editName">Choose another name</button>
      </div>
      <footer>
        <button :disabled="busy" @click="emit('close')">Close</button>
        <button v-if="!duplicate" :disabled="busy || unknown" @click="editName">Back</button>
        <button v-if="unknown" :disabled="busy" @click="check">Check database</button>
        <button class="primary" :disabled="busy || unknown || duplicate || confirmation !== pending.request.name" @click="create">{{ busy ? 'Working…' : 'Create database' }}</button>
      </footer>
    </template>
    <div v-if="error && !pending" class="error-notice" role="alert"><strong>Check database name</strong><p>{{ error }}</p></div>
    <p v-if="inspection" role="status">{{ inspection }}</p>
    <button v-if="busy && operation" @click="cancel">Cancel creation</button>
    <p v-if="busy" role="status">{{ operation ? 'Creating database… Cancellation does not prove creation was undone.' : 'Checking…' }}</p>
  </dialog>
</template>

<style scoped>
.database-dialog { width: min(620px, 90vw); max-height: 85vh; overflow: auto; }
label { display: grid; gap: 6px; }
footer { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px; margin-top: 18px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
.server-details { display: grid; gap: 8px; margin: 0 0 20px; padding: 14px; background: var(--bg); border: 1px solid var(--line); border-radius: 6px; }
.server-details div { display: grid; grid-template-columns: 90px minmax(0, 1fr); gap: 12px; }
dt { color: var(--muted); font-size: 13px; }
dd { margin: 0; overflow-wrap: anywhere; font-size: 13px; font-weight: 600; }
.permission-note { border-left: 3px solid var(--amber); padding: 8px 12px; margin-bottom: 20px; background: #f2cc8f08; }
.permission-note strong { color: var(--amber); font-size: 13px; }
.permission-note p { margin: 4px 0 0; color: #dbe5ef; line-height: 1.5; }
h3 { font-size: 15px; margin: 0 0 10px; }
pre { background: var(--bg); border: 1px solid var(--line); padding: 14px; border-radius: 6px; }
.field-help { margin: 8px 0 16px; }
.name-example { color: #dbe5ef; overflow-wrap: anywhere; }
.error-notice { border: 1px solid #df8585; border-left-width: 4px; background: #df85850c; padding: 12px; border-radius: 6px; margin-top: 16px; }
.error-notice strong { color: #ffb4b4; }
.error-notice p { color: #f0d4d4; margin: 6px 0; line-height: 1.5; }
.error-notice button { margin-top: 6px; }
</style>
