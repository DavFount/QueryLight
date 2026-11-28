<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { application } from '../../wailsjs/go/models'

const props = defineProps<{
  queries: application.SavedQuery[]
  connectionName: string
  schemas: string[]
  editorSchema: string
  canSave: boolean
  busy: boolean
  error: string
}>()

const emit = defineEmits<{
  save: [name: string]
  rename: [id: string, name: string]
  delete: [query: application.SavedQuery]
  open: [query: application.SavedQuery]
  reload: []
  close: []
}>()

const dialog = ref<HTMLDialogElement>()
const name = ref('')
const renameID = ref('')
const renameName = ref('')

onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => dialog.value?.close())

watch(() => props.queries, () => {
  name.value = ''
  renameID.value = ''
})

function startRename(query: application.SavedQuery) {
  renameID.value = query.id
  renameName.value = query.name
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog saved-dialog" aria-labelledby="saved-query-title"
    @cancel.prevent="emit('close')">
    <header>
      <div>
        <h2 id="saved-query-title">Saved queries</h2>
        <p>{{ connectionName }}</p>
      </div>
      <button autofocus @click="emit('close')">Close</button>
    </header>

    <form @submit.prevent="emit('save', name)">
      <label>
        Save current SQL
        <input v-model="name" :disabled="busy || !canSave" required maxlength="100"
          placeholder="e.g. Check latest Ops Dashboard migration" />
      </label>
      <button type="submit" :disabled="busy || !canSave || !name.trim()">Save query</button>
    </form>
    <p>Saved SQL stays on this device as plain text until you delete it<span v-if="editorSchema">. Editor schema: {{ editorSchema }}</span>.</p>

    <p v-if="error" role="alert">{{ error }}
      <button :disabled="busy" @click="emit('reload')">Reload saved queries</button>
    </p>
    <ul v-if="queries.length">
      <li v-for="query in queries" :key="query.id">
        <form v-if="renameID === query.id" class="rename-form" @submit.prevent="emit('rename', query.id, renameName)">
          <label>
            New query name
            <input v-model="renameName" :disabled="busy" required maxlength="100" />
          </label>
          <button type="submit" :disabled="busy || !renameName.trim()">Save name</button>
          <button type="button" :disabled="busy" @click="renameID = ''">Cancel rename</button>
        </form>
        <template v-else>
          <div class="saved-query-summary">
            <strong>{{ query.name }}</strong>
            <small>{{ query.schema || 'No default schema' }} · {{ query.mode === 'statement' ? 'Statement' : 'Rows' }}</small>
            <code>{{ query.sql.trim().slice(0, 140) }}{{ query.sql.trim().length > 140 ? '…' : '' }}</code>
          </div>
          <div class="saved-query-actions">
            <button :disabled="busy || Boolean(query.schema && !schemas.includes(query.schema))"
              :title="query.schema && !schemas.includes(query.schema) ? 'This schema is unavailable for the current connection' : undefined"
              @click="emit('open', query)">Open SQL</button>
            <button :disabled="busy" @click="startRename(query)">Rename</button>
            <button :disabled="busy" @click="emit('delete', query)">Delete</button>
          </div>
        </template>
      </li>
    </ul>
    <p v-else-if="busy" role="status">Loading saved queries…</p>
    <p v-else-if="!error">No saved queries for this connection.</p>
  </dialog>
</template>

<style scoped>
.saved-dialog { width: min(800px, calc(100vw - 32px)); max-height: 80vh; overflow: auto; color: inherit; }
.saved-dialog::backdrop { background: #080e16ba; backdrop-filter: blur(3px); }
header { display: flex; align-items: start; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
header h2 { margin-bottom: 4px; }
header p { margin: 0; overflow-wrap: anywhere; }
form { display: flex; align-items: end; flex-wrap: wrap; gap: 8px; }
form label { flex: 1 1 200px; min-width: 0; display: grid; gap: 6px; }
form input { width: 100%; padding: 8px 10px; }
ul { max-height: 42vh; overflow-y: auto; list-style: none; padding: 0 6px 0 0; margin: 0; }
li { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; padding: 10px 0; border-top: 1px solid var(--line); }
small, code { display: block; overflow-wrap: anywhere; }
small { color: var(--muted); }
.saved-query-summary { min-width: 0; flex: 1 1 220px; overflow-wrap: anywhere; }
.saved-query-actions { display: flex; flex-wrap: wrap; gap: 6px; }
.rename-form { flex: 1; }
</style>
