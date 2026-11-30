<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { application } from '../../wailsjs/go/models'
import { checked, db, message } from '../services/database'
import TableDesign from './TableDesign.vue'

const props = defineProps<{ connectionID: string; engine: string; schema: string; table: string; editable: boolean; blocked: boolean }>()
const emit = defineEmits<{ changed: []; rename: []; drop: [] }>()
const definition = ref<application.StructureReply>()
const loading = ref(false)
const error = ref('')
const change = ref<{ action: string; existing?: string; type?: string }>()
let alive = true

async function load() {
  loading.value = true
  error.value = ''
  try {
    const result = checked(await db.GetTableStructure(props.connectionID, props.schema, props.table))
    if (alive) definition.value = result
  } catch (reason) {
    if (alive) error.value = message(reason)
  } finally {
    if (alive) loading.value = false
  }
}
function start(action: string, existing?: string, type?: string) {
  if (props.blocked || loading.value || error.value || !props.editable) return
  change.value = { action, existing, type }
}
function applied() {
  change.value = undefined
  emit('changed')
  void load()
}
function columnAction(event: Event, column: application.StructureColumn) {
  const menu = event.target as HTMLSelectElement
  const action = menu.value
  menu.value = ''
  if (action) start(action, column.name, column.type)
}
onMounted(load)
onBeforeUnmount(() => { alive = false })
</script>
<template>
  <section class="table-structure" aria-label="Table structure">
    <header>
      <h2>Columns</h2>
      <div v-if="editable" class="structure-actions">
        <button :disabled="blocked" @click="emit('rename')">Rename table</button>
        <button :disabled="blocked" @click="emit('drop')">Delete table</button>
        <button :disabled="loading" @click="load">Refresh structure</button>
        <button class="primary" :disabled="blocked || loading || Boolean(error)" @click="start('add')">Add column</button>
      </div>
    </header>
    <p v-if="blocked" class="result-notice">Finish or discard changes in Data before editing the structure.</p>
    <p v-if="loading" role="status">Loading table structure…</p>
    <p v-if="error" role="alert">{{ error }} <button :disabled="loading" @click="load">Retry</button></p>
    <template v-if="definition">
      <p v-if="engine === 'postgresql'" class="result-notice">Owner: <strong>{{ definition.owner }}</strong>. Renaming or changing this table requires ownership rights and the applicable schema permissions; SELECT/UPDATE grants alone do not allow it.</p>
      <div class="structure-scroll">
        <table aria-label="Columns">
          <thead><tr><th scope="col">Name</th><th scope="col">Type</th><th scope="col">Nullable</th><th scope="col">Default</th><th v-if="editable" scope="col">Change</th></tr></thead>
          <tbody>
            <tr v-for="column in definition.columns" :key="column.name">
              <th scope="row">{{ column.name }}</th>
              <td><code>{{ column.type }}</code></td>
              <td>{{ column.nullable ? 'Yes' : 'No' }}</td>
              <td><code v-if="column.hasDefault">{{ column.default }}</code><span v-else>—</span></td>
              <td v-if="editable">
                <select :aria-label="`Edit column ${column.name}`" :disabled="blocked || loading || Boolean(error)" @change="columnAction($event, column)">
                  <option value="">Edit…</option>
                  <option value="rename">Rename</option><option value="type">Change type</option>
                  <option :value="column.nullable ? 'required' : 'nullable'">{{ column.nullable ? 'Require a value' : 'Allow NULL' }}</option>
                  <option value="set_default">Set default</option><option v-if="column.hasDefault" value="drop_default">Remove default</option>
                  <option value="drop">Delete column</option>
                </select>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <header>
        <h2>Keys and constraints</h2>
        <div v-if="editable" class="structure-actions">
          <button v-if="!definition.constraints.some(item => item.kind === 'PRIMARY KEY')" :disabled="blocked || loading || Boolean(error)" @click="start('primary')">Set primary key</button>
          <button :disabled="blocked || loading || Boolean(error)" @click="start('foreign')">Add foreign key</button>
          <button :disabled="blocked || loading || Boolean(error)" @click="start('check')">Add check constraint</button>
        </div>
      </header>
      <div class="structure-scroll" v-if="definition.constraints.length">
        <table aria-label="Keys and constraints">
          <thead><tr><th scope="col">Name</th><th scope="col">Kind</th><th scope="col">Columns</th></tr></thead>
          <tbody><tr v-for="item in definition.constraints" :key="item.name"><th scope="row">{{ item.name }}</th><td>{{ item.kind }}</td><td>{{ item.columns || '—' }}</td></tr></tbody>
        </table>
      </div>
      <p v-else>No keys or constraints</p>
      <header>
        <h2>Indexes</h2>
        <div v-if="editable" class="structure-actions">
          <button :disabled="blocked || loading || Boolean(error)" @click="start('index')">Add index</button>
          <button :disabled="blocked || loading || Boolean(error)" @click="start('unique')">Add unique index</button>
        </div>
      </header>
      <div class="structure-scroll" v-if="definition.indexes.length">
        <table aria-label="Indexes">
          <thead><tr><th scope="col">Name</th><th scope="col">Kind</th><th scope="col">Columns</th></tr></thead>
          <tbody><tr v-for="item in definition.indexes" :key="item.name"><th scope="row">{{ item.name }}</th><td>{{ item.kind }}</td><td>{{ item.columns || '—' }}</td></tr></tbody>
        </table>
      </div>
      <p v-else>No indexes</p>
    </template>
    <TableDesign v-if="change && definition" :connection-i-d="connectionID" :engine="engine" :schema="schema" :table="table"
      :columns="definition.columns" :action="change.action" :existing="change.existing" :current-type="change.type"
      @close="change = undefined" @applied="applied" />
  </section>
</template>
<style scoped>
.table-structure { padding: 14px 18px; min-height: 0; flex: 1; overflow: auto; }
header { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; justify-content: space-between; margin: 14px 0 8px; }
header:first-child { margin-top: 0; }
h2 { font-size: 1.05rem; margin: 0; }
.structure-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.structure-scroll { overflow-x: auto; border: 1px solid var(--line); border-radius: 8px; }
table { width: 100%; border-collapse: collapse; text-align: left; font-size: .92rem; }
th, td { padding: 9px 12px; border-bottom: 1px solid var(--line); }
thead { background: var(--panel); }
tbody tr:last-child > * { border-bottom: 0; }
tbody tr:hover { background: var(--panel); }
code { overflow-wrap: anywhere; }
</style>
