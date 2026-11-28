<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { application } from '../../wailsjs/go/models'

defineProps<{
  history?: application.HistoryReply
  connectionName: string
  schemas: string[]
  busy: boolean
  error: string
}>()
const emit = defineEmits<{
  change: [enabled: boolean]
  clear: []
  open: [entry: application.HistoryEntry]
  reload: []
  close: []
}>()
const dialog = ref<HTMLDialogElement>()
onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => dialog.value?.close())

function change(event: Event, current: boolean) {
  const input = event.currentTarget as HTMLInputElement
  const enabled = input.checked
  input.checked = current
  emit('change', enabled)
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog history-dialog" aria-labelledby="history-title"
    @cancel.prevent="emit('close')">
    <header class="history-heading">
      <div>
        <h2 id="history-title">Query history</h2>
        <p>{{ connectionName }}</p>
      </div>
      <button autofocus @click="emit('close')">Close</button>
    </header>
    <div class="history-controls">
      <label v-if="history">
        <input type="checkbox" :checked="history.enabled" :disabled="busy"
          @change="change($event, history.enabled)" />
        Keep query history
      </label>
      <button v-if="history?.entries.length" :disabled="busy" @click="emit('clear')">Clear history for this connection</button>
      <button v-if="error" :disabled="busy" @click="emit('reload')">Reload history</button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="busy && !history" role="status">Loading query history…</p>
    <p v-if="history">Submitted SQL is stored as plain text on this device for up to 30 days.</p>
    <ul v-if="history?.entries.length">
      <li v-for="entry in history.entries" :key="entry.id">
        <div>
          <small>{{ new Date(entry.recordedAt).toLocaleString() }} · {{ entry.schema || 'No default database' }} · {{ entry.mode }}</small>
          <code>{{ entry.sql.trim().slice(0, 160) }}</code>
        </div>
        <button :disabled="busy || Boolean(entry.schema && !schemas.includes(entry.schema))"
          :title="entry.schema && !schemas.includes(entry.schema) ? 'This database is unavailable for the current connection' : undefined"
          @click="emit('open', entry)">Open SQL</button>
      </li>
    </ul>
    <p v-else-if="history">No queries recorded for this connection.</p>
  </dialog>
</template>

<style scoped>
.history-dialog { width: min(760px, calc(100vw - 32px)); max-height: 80vh; overflow: auto; color: inherit; }
.history-dialog::backdrop { background: #080e16ba; backdrop-filter: blur(3px); }
.history-heading { display: flex; align-items: start; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.history-heading h2 { margin-bottom: 4px; }
.history-heading p { margin: 0; overflow-wrap: anywhere; }
.history-controls { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.history-controls label { display: flex; align-items: center; gap: 7px; }
p, small { color: var(--muted); }
p { margin: 8px 0; font-size: 13px; }
ul { max-height: 48vh; overflow-y: auto; list-style: none; padding: 0 6px 0 0; margin: 0; }
li { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 0; border-top: 1px solid var(--line); }
code { display: block; overflow-wrap: anywhere; }
li button { flex-shrink: 0; }
</style>
