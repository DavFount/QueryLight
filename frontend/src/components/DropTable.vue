<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { application } from '../../wailsjs/go/models'
import { queriesMentioningTable } from '../features/saved-query-references'
import { checked, db, message, DatabaseError } from '../services/database'

const props = defineProps<{ connectionID: string; engine: string; schema: string; table: string }>()
const emit = defineEmits<{ close: []; dropped: []; uncertain: [] }>()
const dialog = ref<HTMLDialogElement>()
const confirmation = ref('')
const statement = ref('')
const matches = ref<application.SavedQuery[]>([])
const busy = ref(false)
const error = ref('')
const unknown = ref(false)
const request = () => ({ connectionID: props.connectionID, schema: props.schema, table: props.table, confirmation: confirmation.value })

async function review() {
  busy.value = true
  error.value = ''
  try {
    const [preview, saved] = await Promise.all([db.PreviewTableDrop(request()), db.ListSavedQueries(props.connectionID)])
    matches.value = queriesMentioningTable(checked(saved).queries ?? [], props.engine, props.table)
    statement.value = checked(preview).sql
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}

async function drop() {
  if (!statement.value || confirmation.value !== props.table || busy.value || unknown.value) return
  busy.value = true
  error.value = ''
  let id = ''
  try {
    id = checked(await db.StartTableDrop(request())).id
    for (;;) {
      const operation = await db.GetOperation(id)
      if (operation.status === 'running') {
        await new Promise(resolve => setTimeout(resolve, 180))
        continue
      }
      unknown.value = Boolean(operation.error?.outcomeUnknown || operation.error?.code === 'expired')
      checked(operation)
      if (operation.status !== 'succeeded') throw new Error('Deletion could not be confirmed.')
      emit('dropped')
      return
    }
  } catch (reason) {
    if (!(reason instanceof DatabaseError)) unknown.value = true
    error.value = unknown.value ? 'Deletion could not be confirmed. Check the explorer before taking further action.' : message(reason)
    if (unknown.value) emit('uncertain')
  } finally {
    if (id) await db.ReleaseOperation(id).catch(() => {})
    busy.value = false
  }
}
onMounted(() => {
  dialog.value?.showModal()
  void review()
})
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog drop-dialog" aria-labelledby="drop-table-title" @cancel.prevent="!busy && emit('close')">
    <h2 id="drop-table-title">Delete table</h2>
    <p>This permanently deletes <strong>{{ schema }} / {{ table }}</strong> and its data.</p>
    <p v-if="busy" role="status">{{ statement ? 'Deleting table…' : 'Loading SQL and saved-query references…' }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="statement">
      <pre>{{ statement }}</pre>
      <template v-if="matches.length">
        <h3>Saved queries that may reference this table</h3>
        <p>These queries may need editing after deletion.</p>
        <ul>
          <li v-for="query in matches" :key="query.id">
            <details><summary>{{ query.name }} · {{ query.schema || 'Default schema' }}</summary><pre>{{ query.sql }}</pre></details>
          </li>
        </ul>
      </template>
      <p v-if="engine !== 'postgresql'">Dependent views can become invalid after deletion.</p>
      <form @submit.prevent="drop">
        <label>Type the table name to confirm
          <input v-model="confirmation" :disabled="busy || unknown" autocomplete="off" spellcheck="false" />
        </label>
        <footer>
          <button type="button" :disabled="busy" @click="emit('close')">{{ unknown ? 'Close' : 'Cancel' }}</button>
          <button class="danger" :disabled="busy || unknown || confirmation !== table">Delete table</button>
        </footer>
      </form>
    </template>
    <footer v-else>
      <button :disabled="busy" @click="emit('close')">Cancel</button>
      <button v-if="error" :disabled="busy" @click="review">Retry review</button>
    </footer>
  </dialog>
</template>

<style scoped>
.drop-dialog { width: min(680px, 90vw); max-height: 80vh; overflow: auto; }
label { display: grid; gap: 6px; }
footer { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; max-height: 180px; overflow: auto; }
</style>
