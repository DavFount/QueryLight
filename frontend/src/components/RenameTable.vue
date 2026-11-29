<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { application } from '../../wailsjs/go/models'
import { checked, db, message } from '../services/database'

const props = defineProps<{ connectionID: string; engine: string; schema: string; table: string }>()
const emit = defineEmits<{ close: []; renamed: [name: string]; uncertain: [] }>()
const dialog = ref<HTMLDialogElement>()
const newName = ref(props.table)
const pending = ref<{ request: application.RenameTableRequest; sql: string }>()
const busy = ref(false)
const error = ref('')
const unknown = ref(false)
const renamedTo = ref('')
const candidates = ref<application.SavedQuery[]>([])
const updated = ref<string[]>([])
const editing = ref<application.SavedQuery>()
const sql = ref('')
const oldName = props.table.toLowerCase()
const quotedOldName = props.engine === 'postgresql' ? oldName.replaceAll('"', '""') : oldName.replaceAll('`', '``')
function findCandidates(queries: application.SavedQuery[]) {
  candidates.value = queries.filter(query => {
    const text = query.sql.toLowerCase()
    return text.includes(oldName) || text.includes(quotedOldName)
  })
}
async function reloadQueries() {
  error.value = ''
  editing.value = undefined
  busy.value = true
  try {
    findCandidates(checked(await db.ListSavedQueries(props.connectionID)).queries ?? [])
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}
function close() {
  if (busy.value) return
  if (renamedTo.value) emit('renamed', renamedTo.value)
  else emit('close')
}
async function saveQuery() {
  const query = editing.value
  if (!query || busy.value || query.sql === sql.value) return
  error.value = ''
  busy.value = true
  try {
    const reply = checked(await db.UpdateSavedQuerySQL(props.connectionID, query.id, query.sql, sql.value))
    updated.value.push(query.name)
    findCandidates(reply.queries ?? [])
    editing.value = undefined
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}
onMounted(() => dialog.value?.showModal())

async function review() {
  busy.value = true
  error.value = ''
  try {
    const request = { connectionID: props.connectionID, schema: props.schema, table: props.table, newName: newName.value }
    const reply = checked(await db.PreviewTableRename(request))
    pending.value = { request, sql: reply.sql }
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}

async function rename() {
  const next = pending.value
  if (!next || busy.value || unknown.value) return
  busy.value = true
  error.value = ''
  let operationID = ''
  try {
    operationID = checked(await db.StartTableRename(next.request)).id
    for (;;) {
      const operation = await db.GetOperation(operationID)
      if (operation.status === 'running') {
        await new Promise(resolve => setTimeout(resolve, 180))
        continue
      }
      unknown.value = Boolean(operation.error?.outcomeUnknown || operation.error?.code === 'expired')
      checked(operation)
      if (operation.status !== 'succeeded') throw new Error('Rename could not be confirmed.')
      renamedTo.value = next.request.newName
      await reloadQueries()
      if (!error.value && !candidates.value.length) emit('renamed', renamedTo.value)
      return
    }
  } catch (reason) {
    if (!(reason instanceof Error && 'details' in reason)) unknown.value = true
    error.value = unknown.value ? 'Rename could not be confirmed. Check the explorer for both names before retrying.' : message(reason)
    if (unknown.value) emit('uncertain')
  } finally {
    if (operationID) await db.ReleaseOperation(operationID).catch(() => {})
    busy.value = false
  }
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog rename-dialog" aria-labelledby="rename-table-title" @cancel.prevent="close">
    <h2 id="rename-table-title">{{ renamedTo ? 'Review saved queries' : 'Rename table' }}</h2>
    <p>{{ schema }} / {{ table }}</p>
    <section v-if="renamedTo">
      <p>Table renamed to <strong>{{ renamedTo }}</strong>. Review saved SQL that mentions the previous name.</p>
      <form v-if="editing" @submit.prevent="saveQuery">
        <label>{{ editing.name }}
          <textarea v-model="sql" rows="8" :disabled="busy" required spellcheck="false" />
        </label>
        <footer>
          <button type="button" :disabled="busy" @click="editing = undefined">Back</button>
          <button class="primary" :disabled="busy || sql === editing.sql">Save SQL</button>
        </footer>
      </form>
      <ul v-else>
        <li v-for="query in candidates" :key="query.id">
          <button :disabled="busy" @click="editing = query; sql = query.sql">{{ query.name }} · {{ query.schema || 'Default schema' }}</button>
        </li>
      </ul>
      <p v-if="updated.length" role="status">Saved changes to {{ updated.join(', ') }}.</p>
      <footer>
        <button v-if="error" :disabled="busy" @click="reloadQueries">Reload saved queries</button>
        <button :disabled="busy" @click="close">Done</button>
      </footer>
    </section>
    <form v-else-if="!pending" @submit.prevent="review">
      <label>New name <input v-model="newName" required autofocus :disabled="busy" /></label>
      <footer>
        <button type="button" :disabled="busy" @click="emit('close')">Cancel</button>
        <button class="primary" :disabled="busy || newName === table">Review SQL</button>
      </footer>
    </form>
    <template v-else>
      <pre>{{ pending.sql }}</pre>
      <footer>
        <button :disabled="busy" @click="emit('close')">Close</button>
        <button :disabled="busy || unknown" @click="pending = undefined; error = ''">Back</button>
        <button class="primary" :disabled="busy || unknown" @click="rename">{{ busy ? 'Renaming…' : 'Rename table' }}</button>
      </footer>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </dialog>
</template>

<style scoped>
.rename-dialog { width: min(620px, 90vw); max-height: 80vh; overflow: auto; }
label { display: grid; gap: 6px; }
textarea { font-family: monospace; resize: vertical; }
ul { padding-left: 20px; }
li { margin: 8px 0; }
footer { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
</style>
