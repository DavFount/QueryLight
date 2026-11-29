<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { application } from '../../wailsjs/go/models'
import { checked, db, message } from '../services/database'
const props = defineProps<{ connectionID: string; engine: string; database: string; schema: string; kind: 'schema' | 'table' }>()
const emit = defineEmits<{ close: []; created: [string] }>()
const dialog = ref<HTMLDialogElement>()
const schema = ref(props.kind === 'table' ? props.schema : '')
const table = ref('')
const columns = ref<application.CreateColumn[]>([])
const postgres = props.engine === 'postgresql'
const types = [
  'text', 'integer', 'bigint', 'boolean', 'numeric', 'date',
  ...(postgres ? ['uuid', 'timestamp with time zone'] :
    ['varchar(255)', 'datetime', 'timestamp', 'decimal(20, 6)', 'json', 'blob', 'double']),
]
const pending = ref<{ request: application.CreateObjectRequest; sql: string }>()
const busy = ref(false)
const error = ref('')
const unknown = ref(false)
let nextKey = 0
const keys = ref<number[]>([])
function addColumn() {
  keys.value.push(++nextKey)
  columns.value.push(new application.CreateColumn({ name: '', type: 'text', nullable: true, primaryKey: false, defaultMode: 'none', defaultValue: '' }))
}
function removeColumn(index: number) {
  keys.value.splice(index, 1)
  columns.value.splice(index, 1)
}
if (props.kind === 'table') addColumn()
onMounted(() => dialog.value?.showModal())

async function review() {
  error.value = ''
  busy.value = true
  try {
    const request = new application.CreateObjectRequest({
      connectionID: props.connectionID, schema: schema.value, table: table.value,
      columns: columns.value.map(column => new application.CreateColumn({ ...column })),
    })
    const reply = checked(await db.PreviewCreateObject(request))
    pending.value = { request, sql: reply.sql }
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}

async function create() {
  if (!pending.value || busy.value || unknown.value) return
  busy.value = true
  error.value = ''
  let operation = ''
  try {
    operation = checked(await db.StartCreateObject(pending.value.request)).id
    for (;;) {
      const reply = await db.GetOperation(operation)
      if (reply.status !== 'running') {
        unknown.value = Boolean(reply.error?.outcomeUnknown) || reply.error?.code === 'expired'
        checked(reply)
        if (reply.status !== 'succeeded') throw new Error('Creation could not be confirmed.')
        emit('created', pending.value.request.schema)
        return
      }
      await new Promise(resolve => setTimeout(resolve, 180))
    }
  } catch (reason) {
    if (operation && !(reason instanceof Error && 'details' in reason)) unknown.value = true
    error.value = unknown.value ? 'Creation could not be confirmed. Refresh the explorer before retrying.' : message(reason)
  } finally {
    if (operation) await db.ReleaseOperation(operation).catch(() => {})
    busy.value = false
  }
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog create-dialog" aria-labelledby="create-title" @cancel.prevent="!busy && emit('close')">
    <h2 id="create-title">Create {{ kind }}</h2>
    <p><template v-if="postgres">{{ database }}<template v-if="kind === 'table'"> / </template></template>{{ kind === 'table' ? schema : '' }}</p>
    <form v-if="!pending" @submit.prevent="review">
      <label v-if="kind === 'schema'">Schema name <input v-model="schema" required /></label>
      <template v-else>
        <label>Table name <input v-model="table" required /></label>
        <fieldset v-for="(column, index) in columns" :key="keys[index]">
          <legend>Column {{ index + 1 }}</legend>
          <label>Name <input v-model="column.name" required /></label>
          <label>Type <select v-model="column.type"><option v-for="type in types" :key="type">{{ type }}</option></select></label>
          <label><input v-model="column.primaryKey" type="checkbox" /> Primary key</label>
          <label><input v-model="column.nullable" :disabled="column.primaryKey" type="checkbox" /> Allow NULL</label>
          <label>Default <select v-model="column.defaultMode">
            <option value="none">None</option><option value="null">NULL</option>
            <option value="value">Literal value</option><option value="identity">{{ postgres ? 'Identity' : 'Auto increment' }}</option>
          </select></label>
          <label v-if="column.defaultMode === 'value'">Literal value <input v-model="column.defaultValue" /></label>
          <button v-if="columns.length > 1" type="button" @click="removeColumn(index)">Remove column</button>
        </fieldset>
        <button type="button" :disabled="columns.length >= 64" @click="addColumn">Add column</button>
      </template>
      <footer>
        <button type="button" :disabled="busy" @click="emit('close')">Cancel</button>
        <button class="primary" :disabled="busy">Review SQL</button>
      </footer>
    </form>
    <template v-else>
      <pre>{{ pending.sql }}</pre>
      <footer>
        <button :disabled="busy" @click="emit('close')">Close</button>
        <button :disabled="busy || unknown" @click="pending = undefined; error = ''">Back</button>
        <button class="primary" :disabled="busy || unknown" @click="create">{{ busy ? 'Creating…' : 'Create ' + kind }}</button>
      </footer>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </dialog>
</template>

<style scoped>
.create-dialog { width: min(720px, 90vw); max-height: 80vh; overflow: auto; }
fieldset { border: 1px solid var(--line); margin: 12px 0; display: flex; flex-wrap: wrap; align-items: end; gap: 10px; }
label { display: inline-grid; gap: 4px; }
label:has(input[type=checkbox]) { display: flex; align-items: center; }
footer { display: flex; justify-content: flex-end; gap: 8px; margin-top: 16px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
</style>
