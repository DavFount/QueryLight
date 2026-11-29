<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { checked, db, message } from '../services/database'
import type { application } from '../../wailsjs/go/models'
import ReviewedChange from './ReviewedChange.vue'
const props = defineProps<{ connectionID: string; engine: string; database: string; schema: string }>()
const emit = defineEmits<{ close: [] }>()
const postgres = props.engine === 'postgresql'
const action = ref('grant')
const scope = ref(postgres ? 'schema' : 'database')
const role = ref('')
const host = ref('')
const observedHost = ref('')
const hostTouched = ref(false)
onMounted(async () => {
  if (postgres) return
  try {
    const reply = checked(await db.AccountClientHost(props.connectionID))
    observedHost.value = reply.host
    if (!hostTouched.value) host.value = reply.host
  } catch {
    // The host can still be entered explicitly.
  }
})
const target = ref(props.schema)
const object = ref('')
const selected = ref<string[]>([])
const password = ref('')
const options = computed(() => {
  if (scope.value === 'schema') return ['USAGE', 'CREATE']
  if (scope.value === 'sequence') return ['USAGE', 'SELECT', 'UPDATE']
  if (postgres && scope.value === 'database') return ['CONNECT', 'CREATE', 'TEMPORARY']
  return ['SELECT', 'INSERT', 'UPDATE', 'DELETE', 'REFERENCES', ...(postgres ? [] : ['ALTER', 'DROP', 'INDEX', ...(scope.value === 'database' ? ['CREATE'] : [])])]
})
watch(scope, value => { target.value = value === 'database' && postgres ? props.database : props.schema })
const request = () => ({
  connectionID: props.connectionID, action: action.value, role: role.value, host: host.value,
  scope: scope.value, schema: target.value, object: object.value, privilege: '',
  privileges: options.value.filter(option => selected.value.includes(option)), password: password.value,
})
const checkedAccess = ref<application.AccessCheckReply>()
const checkError = ref('')
const checking = ref(false)
const targetReady = computed(() => Boolean(role.value.trim() && target.value.trim() &&
  (postgres || host.value.trim()) && (!['table', 'sequence'].includes(scope.value) || object.value.trim())))
let targetRevision = 0
watch([role, host, scope, target, object, action], () => {
  targetRevision++
  selected.value = []
  checkedAccess.value = undefined
  checkError.value = ''
})
async function checkAccess() {
  if (!targetReady.value || checking.value) return
  const revision = targetRevision
  checking.value = true
  checkError.value = ''
  try {
    const reply = checked(await db.CheckAccess({ ...request(), privileges: options.value, password: '' }))
    if (revision === targetRevision) checkedAccess.value = reply
  } catch (reason) {
    if (revision === targetRevision) checkError.value = message(reason)
  } finally {
    checking.value = false
  }
}
</script>
<template>
  <ReviewedChange title="Permissions and accounts" :preview="() => db.PreviewAccess({ ...request(), password: '' })" :start="() => db.StartAccess(request())"
    :destructive="action === 'revoke'" :review-disabled="action !== 'create' && (!targetReady || !selected.length)" @applied="emit('close')" @close="emit('close')">
    <label>Action <select v-model="action"><option value="grant">Grant permissions</option><option value="revoke">Revoke permissions</option><option value="create">Create login</option></select></label>
    <label>{{ postgres ? 'Role name' : 'Account name' }} <input v-model="role" required /></label>
    <label v-if="!postgres">Account host
      <input v-model="host" required @input="hostTouched = true" />
      <small v-if="observedHost">The database sees this connection from {{ observedHost }}.</small>
      <small v-else>Enter the client host as seen by the database.</small>
    </label>
    <label v-if="action === 'create'">Password <input v-model="password" type="password" autocomplete="new-password" required /></label>
    <template v-else>
      <label>Scope <select v-model="scope"><option value="database">Database</option><option v-if="postgres" value="schema">Schema</option><option value="table">Table</option><option v-if="postgres" value="sequence">Sequence</option></select></label>
      <label>{{ scope === 'database' || !postgres ? 'Database name' : 'Schema name' }} <input v-model="target" required /></label>
      <label v-if="['table','sequence'].includes(scope)">Object name <input v-model="object" required /></label>
      <fieldset class="privilege-picker">
        <legend>Privileges to {{ action }}</legend>
        <div class="privilege-grid">
          <label v-for="choice in options" :key="choice" class="privilege-option">
            <input v-model="selected" type="checkbox" :value="choice" />
            <span>{{ choice }}</span>
            <small v-if="checkedAccess">{{ checkedAccess.granted.includes(choice) ? 'Has access' : 'No grant found' }}</small>
          </label>
        </div>
        <div class="privilege-actions">
          <button type="button" :disabled="!selected.length" @click="selected = []">Clear selection</button>
          <button type="button" :disabled="checking || !targetReady" @click="checkAccess">{{ checking ? 'Checking…' : 'Check current access' }}</button>
        </div>
      </fieldset>
      <p v-if="checkedAccess" role="status">{{ checkedAccess.direct ? 'Showing visible direct grants. Role membership can also provide access.' : 'Showing effective access for this role, including inherited permissions.' }}</p>
      <p v-if="checkError" role="alert">{{ checkError }}</p>
    </template>
  </ReviewedChange>
</template>

<style scoped>
.privilege-picker { border: 1px solid var(--line); border-radius: 8px; padding: 12px; }
.privilege-picker legend { padding: 0 6px; }
.privilege-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(145px, 1fr)); gap: 8px; }
.privilege-picker .privilege-option { display: grid; grid-template-columns: auto 1fr; gap: 4px 8px; align-items: center; padding: 8px; background: var(--panel); border: 1px solid var(--line); border-radius: 6px; }
.privilege-option small { grid-column: 2; color: var(--muted); }
.privilege-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
</style>
