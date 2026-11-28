<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { application } from '../../wailsjs/go/models'

const props = defineProps<{
  columns: application.Column[]
  filters: application.PostgresPreviewFilter[]
  busy: boolean
}>()
const emit = defineEmits<{ change: [filters: application.PostgresPreviewFilter[]] }>()
const column = ref('')
const op = ref('contains')
const value = ref('')
const takesValue = computed(() => op.value === 'contains' || op.value === 'equals')
const operators: Record<string, string> = {
  contains: 'contains',
  equals: 'equals',
  is_null: 'is NULL',
  is_not_null: 'is not NULL',
}
watch(() => props.columns, (columns) => {
  if (!columns.some((entry) => entry.name === column.value)) column.value = columns[0]?.name ?? ''
}, { immediate: true })

function addFilter() {
  if (props.busy || !column.value || props.filters.length >= 8) return
  const filter = { column: column.value, op: op.value, value: takesValue.value ? value.value : '' }
  if (!props.filters.some((item) => item.column === filter.column && item.op === filter.op && item.value === filter.value)) {
    emit('change', [...props.filters, filter])
  }
}
</script>

<template>
  <section class="preview-filters" aria-label="Table filters">
    <form @submit.prevent="addFilter">
      <label>
        Column
        <select v-model="column" :disabled="busy" aria-label="Filter column">
          <option v-for="entry in columns" :key="entry.name" :value="entry.name">{{ entry.name }}</option>
        </select>
      </label>
      <label>
        Match
        <select v-model="op" :disabled="busy" aria-label="Filter match">
          <option value="contains">Contains text</option>
          <option value="equals">Equals (exact text)</option>
          <option value="is_null">Is NULL</option>
          <option value="is_not_null">Is not NULL</option>
        </select>
      </label>
      <label v-if="takesValue">
        Value
        <input v-model="value" aria-label="Filter value" :disabled="busy" :required="op === 'contains'" maxlength="4096" />
      </label>
      <button type="submit" :disabled="busy || !column || filters.length >= 8">Add filter</button>
      <button v-if="filters.length" type="button" :disabled="busy" @click="emit('change', [])">Clear filters</button>
    </form>
    <ul v-if="filters.length" aria-label="Active filters">
      <li v-for="(filter, index) in filters" :key="index">
        <span>{{ filter.column }} {{ operators[filter.op] }}{{ ['equals', 'contains'].includes(filter.op) ? ` “${filter.value}”` : '' }}</span>
        <button :disabled="busy" :aria-label="`Remove filter ${index + 1} on ${filter.column}`"
          @click="emit('change', filters.filter((_, i) => i !== index))">×</button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.preview-filters { padding: 9px 16px; border-bottom: 1px solid var(--line); background: var(--panel); }
form, ul { display: flex; flex-wrap: wrap; align-items: end; gap: 8px; }
label { display: grid; gap: 3px; font-size: 12px; }
input, select { min-height: 34px; max-width: 220px; }
ul { list-style: none; margin: 8px 0 0; padding: 0; max-height: 90px; overflow: auto; }
li { display: flex; align-items: center; gap: 6px; max-width: 100%; border: 1px solid var(--line); border-radius: 7px; padding-left: 7px; }
li span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
li button { padding: 3px 7px; border: 0; }
</style>
