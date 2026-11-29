<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { application } from '../../wailsjs/go/models'

const props = defineProps<{ table: application.TableMetadata }>()
const emit = defineEmits<{ close: []; queue: [application.InsertDraft] }>()
const fields = reactive(props.table.columns.filter(column => column.insertable).map(column => ({
  column, mode: 'default', text: '',
})))
const dialog = ref<HTMLDialogElement>()
const error = ref('')
onMounted(() => dialog.value?.showModal())

function queue() {
  const values = fields.filter(field => field.mode !== 'default').map(field => ({
    column: field.column.name, mode: field.mode, text: field.mode === 'value' ? field.text : '',
  }))
  if (values.some(value => value.text.includes('\0') || new TextEncoder().encode(value.text).length > 256 * 1024)) {
    error.value = 'Enter values without NUL characters and within 256 KiB per field.'
    return
  }
  emit('queue', new application.InsertDraft({ values }))
}
</script>

<template>
  <dialog ref="dialog" class="confirm-dialog insert-row" aria-labelledby="insert-row-title" @cancel.prevent="emit('close')">
    <form @submit.prevent="queue">
      <h2 id="insert-row-title">Add row</h2>
      <p>Fields left at Server default are omitted. The database fills them using the column definition.</p>
      <fieldset v-for="field in fields" :key="field.column.name">
        <legend>{{ field.column.name }} <small>{{ field.column.dataType }}</small></legend>
        <label>Use
          <select v-model="field.mode">
            <option value="default">Server default</option>
            <option value="value">Value</option>
            <option v-if="field.column.nullable" value="null">NULL</option>
          </select>
        </label>
        <label v-if="field.mode === 'value'">Value <textarea v-model="field.text" rows="2" /></label>
      </fieldset>
      <p v-if="error" role="alert">{{ error }}</p>
      <footer>
        <button type="button" @click="emit('close')">Cancel</button>
        <button class="primary" type="submit">Queue row</button>
      </footer>
    </form>
  </dialog>
</template>

<style scoped>
.insert-row { width: min(680px, 90vw); max-height: 80vh; overflow: auto; }
fieldset { border: 1px solid var(--line); margin: 12px 0; }
legend small { color: var(--muted); }
label { display: inline-grid; gap: 4px; margin-right: 12px; vertical-align: top; }
footer { display: flex; justify-content: flex-end; gap: 8px; }
</style>
