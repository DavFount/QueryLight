<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { application } from '../../wailsjs/go/models'
import { pendingRows, type Drafts, type Cell } from '../features/table-drafts'
const props = defineProps<{ drafts: Drafts; inserts?: application.InsertDraft[]; deletes?: number[]; result: application.QueryResult }>()
const rowCount = computed(() => pendingRows(props.drafts) + (props.inserts?.length ?? 0) + (props.deletes?.length ?? 0))
const cellCount = computed(() => Object.keys(props.drafts).length)
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
const show = (cell: Cell) => cell.kind === 'null' ? 'NULL' : cell.value === '' ? '(empty text)' : cell.value
onMounted(() => dialog.value?.showModal())
</script>
<template>
  <dialog ref="dialog" class="confirm-dialog draft-review" aria-labelledby="draft-review-title" @cancel.prevent="emit('close')">
    <h2 id="draft-review-title">Review local drafts</h2>
    <p>{{ rowCount }} pending {{ rowCount === 1 ? 'row' : 'rows' }} · {{ cellCount }} changed {{ cellCount === 1 ? 'cell' : 'cells' }}</p>
    <article v-for="(draft, key) in drafts" :key="key">
      <strong>{{ result.columns[draft.col].name }} · preview row {{ draft.row + 1 }}</strong>
      <details><summary>Original row key</summary><pre>{{ draft.identity }}</pre></details>
      <div class="draft-values"><div>Original<pre>{{ show(draft.original) }}</pre></div><div>Draft<pre>{{ show(draft.value) }}</pre></div></div>
    </article>
    <article v-for="(row, index) in inserts" :key="index">
      <strong>New row {{ index + 1 }}</strong>
      <p>Omitted fields use server defaults.</p>
      <div v-for="value in row.values" :key="value.column">
        {{ value.column }} <pre>{{ value.mode === 'null' ? 'NULL' : value.text === '' ? '(empty text)' : value.text }}</pre>
      </div>
    </article>
    <article v-for="row in deletes" :key="'delete-' + row">
      <strong>Delete preview row {{ row + 1 }}</strong>
      <dl><template v-for="(cell, index) in result.rows[row]" :key="index">
        <dt>{{ result.columns[index].name }}</dt><dd>{{ show(cell) }}</dd>
      </template></dl>
    </article>
    <button autofocus @click="emit('close')">Back to table</button>
  </dialog>
</template>
<style scoped>
.draft-review { width: min(760px, 90vw); max-height: 80vh; overflow: auto; }
article { border-top: 1px solid var(--line); padding: 12px 0; }
.draft-values { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 140px; overflow: auto; user-select: text; }
dialog::backdrop { background: #080e16ba; }
</style>
