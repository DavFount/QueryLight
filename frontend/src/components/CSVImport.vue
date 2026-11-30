<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { application } from '../../wailsjs/go/models'
import { checked, DatabaseError, db, message } from '../services/database'

const props = defineProps<{ inspectionID: string; schema: string; table: string; metadata: application.TableMetadata }>()
const emit = defineEmits<{ close: []; imported: [count: string]; uncertain: [] }>()
const dialog = ref<HTMLDialogElement>()
const source = ref<application.CSVSourceReply>()
const preview = ref<application.CSVPreviewReply>()
const review = ref<application.CSVImportRequest>()
const delimiter = ref('comma')
const header = ref(true)
const busy = ref(false)
const error = ref('')
const uncertain = ref(false)
const operationID = ref('')
const mappings = ref<{ column: string; empty: string }[]>([])
const writable = computed(() => props.metadata.columns.filter(column => column.insertable))
const hasMapping = computed(() => mappings.value.some(field => field.column))
onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => {
  if (source.value?.token) void db.ReleaseCSVSource(source.value.token).catch(() => {})
})

function request(mapped: boolean) {
  return new application.CSVImportRequest({
    token: source.value?.token ?? '', delimiter: delimiter.value, header: header.value,
    mappings: mapped ? mappings.value.flatMap((field, index) => field.column ? [{ ...field, source: index }] : []) : [],
  })
}
async function readPreview() {
  if (!source.value || busy.value) return
  preview.value = undefined
  mappings.value = []
  error.value = ''
  busy.value = true
  try {
    const result = checked(await db.PreviewCSVImport(request(false)))
    const used = new Set<string>()
    mappings.value = result.headers.map(name => {
      const match = header.value && writable.value.some(column => column.name === name) && !used.has(name)
      if (match) used.add(name)
      return { column: match ? name : '', empty: 'value' }
    })
    preview.value = result
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}
async function choose() {
  if (busy.value || uncertain.value) return
  busy.value = true
  error.value = ''
  try {
    const next = checked(await db.ChooseCSVImport(props.inspectionID))
    if (next.cancelled) return
    source.value = next
    review.value = undefined
  } catch (reason) {
    error.value = message(reason)
    return
  } finally {
    busy.value = false
  }
  await readPreview()
}
async function reviewImport() {
  if (!hasMapping.value || busy.value) return
  error.value = ''
  busy.value = true
  try {
    const next = request(true)
    checked(await db.PreviewCSVImport(next))
    review.value = next
  } catch (reason) {
    error.value = message(reason)
  } finally {
    busy.value = false
  }
}
async function apply() {
  if (!review.value || busy.value || uncertain.value) return
  error.value = ''
  busy.value = true
  try {
    operationID.value = checked(await db.StartCSVImport(review.value)).id
    for (;;) {
      const result = await db.GetOperation(operationID.value)
      if (result.status === 'running') {
        await new Promise(resolve => setTimeout(resolve, 180))
        continue
      }
      uncertain.value = Boolean(result.error?.outcomeUnknown || result.error?.code === 'expired')
      checked(result)
      if (result.status !== 'succeeded' || !result.result) throw new Error('The import could not be confirmed.')
      emit('imported', result.result.affectedRows)
      return
    }
  } catch (reason) {
    if (!(reason instanceof DatabaseError)) uncertain.value = true
    error.value = uncertain.value ? 'The import could not be confirmed. Check the table before trying again.' : message(reason)
    if (uncertain.value) emit('uncertain')
  } finally {
    if (operationID.value) await db.ReleaseOperation(operationID.value).catch(() => {})
    operationID.value = ''
    busy.value = false
  }
}
async function cancel() {
  try { checked(await db.CancelOperation(operationID.value)) }
  catch (reason) { error.value = message(reason) }
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog csv-dialog" aria-labelledby="csv-import-title" @cancel.prevent="!busy && emit('close')">
    <h2 id="csv-import-title">Import CSV</h2>
    <p>{{ schema }} / {{ table }}</p>
    <template v-if="!review">
      <div class="file-options">
        <button :disabled="busy" @click="choose">{{ source ? 'Choose another file' : 'Choose CSV' }}</button>
        <span v-if="source">{{ source.name }}</span>
        <label>Delimiter <select v-model="delimiter" :disabled="busy" @change="readPreview">
          <option value="comma">Comma</option><option value="semicolon">Semicolon</option><option value="tab">Tab</option>
        </select></label>
        <label><input v-model="header" :disabled="busy" type="checkbox" @change="readPreview" /> First row contains column names</label>
      </div>
      <template v-if="preview">
        <h3>Preview</h3>
        <p>{{ preview.rowCount }} rows · Showing up to eight</p>
        <div class="sample"><table aria-label="CSV preview">
          <thead><tr><th>Line</th><th v-for="(name, i) in preview.headers" :key="i">{{ name }}</th></tr></thead>
          <tbody><tr v-for="row in preview.sample" :key="row.line"><td>{{ row.line }}</td><td v-for="(value, i) in row.values" :key="i">{{ value === '' ? '(empty)' : value }}</td></tr></tbody>
        </table></div>
        <h3>Column mapping</h3>
        <div class="mapping"><table aria-label="Column mapping">
          <thead><tr><th>CSV column</th><th>Table column</th><th>Empty field</th></tr></thead>
          <tbody>
            <tr v-for="(field, i) in mappings" :key="i">
              <th scope="row">{{ preview.headers[i] }}</th>
              <td><select v-model="field.column" :aria-label="`Map CSV column ${i + 1}`" :disabled="busy" @change="field.empty = 'value'">
                <option value="">Skip column</option>
                <option v-for="column in writable" :key="column.name" :value="column.name"
                  :disabled="column.name !== field.column && mappings.some(other => other.column === column.name)">{{ column.name }} · {{ column.dataType }}</option>
              </select></td>
              <td><select v-model="field.empty" :aria-label="`Empty field rule for CSV column ${i + 1}`" :disabled="busy || !field.column">
                <option value="value">Empty text</option>
                <option v-if="writable.some(column => column.name === field.column && column.nullable)" value="null">NULL</option>
                <option value="default">Server default</option>
              </select></td>
            </tr>
          </tbody>
        </table></div>
      </template>
      <p v-else-if="!source">UTF-8 · Up to 1 MiB and 1,000 rows</p>
      <footer>
        <button :disabled="busy" @click="emit('close')">Close</button>
        <button v-if="preview" class="primary" :disabled="busy || !hasMapping" @click="reviewImport">Review import</button>
      </footer>
    </template>
    <template v-else>
      <h3>Insert {{ preview?.rowCount }} rows</h3>
      <ul><li v-for="item in review.mappings" :key="item.source">
        {{ preview?.headers[item.source] }} → {{ item.column }} · {{ item.empty === 'default' ? 'Server default' : item.empty === 'null' ? 'NULL' : 'Empty text' }} for empty fields
      </li></ul>
      <p>Unmapped table columns use server defaults. The database checks constraints during import. A failed row rolls back the batch.</p>
      <footer>
        <button v-if="operationID" @click="cancel">Cancel import</button>
        <button v-else :disabled="busy" @click="emit('close')">Close</button>
        <button :disabled="busy || uncertain" @click="review = undefined; error = ''">Back</button>
        <button class="primary" :disabled="busy || uncertain" @click="apply">Import rows</button>
      </footer>
    </template>
    <p v-if="busy" role="status">{{ operationID ? 'Importing rows…' : 'Working…' }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
  </dialog>
</template>

<style scoped>
.csv-dialog { width: min(880px, 92vw); max-height: 88vh; overflow: auto; }
.file-options, footer { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
footer { justify-content: flex-end; margin-top: 16px; }
.sample, .mapping { overflow: auto; max-height: 235px; border: 1px solid var(--line); border-radius: 8px; }
table { width: 100%; border-collapse: collapse; text-align: left; }
th, td { padding: 8px; border-bottom: 1px solid var(--line); }
.sample td { min-width: 90px; max-width: 260px; overflow-wrap: anywhere; white-space: pre-wrap; }
h3 { margin-bottom: 6px; }
</style>
