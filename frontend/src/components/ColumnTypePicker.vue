<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { checked, db, message } from '../services/database'
import type { application } from '../../wailsjs/go/models'
const props = defineProps<{ connectionID: string; engine: string; modelValue: string; listID: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const catalog = ref<application.ColumnTypeChoice[]>([])
const error = ref('')
const types = ['text', 'smallint', 'integer', 'bigint', 'boolean', 'numeric', 'date', 'time', 'timestamp', 'json',
  ...(props.engine === 'postgresql'
    ? ['uuid', 'bytea', 'jsonb', 'interval', 'timestamp with time zone', 'varchar(255)', 'numeric(20, 6)']
    : ['tinyint', 'mediumint', 'varchar(255)', 'datetime', 'decimal(20, 6)', 'blob', 'double', 'varbinary(255)'])]
onMounted(async () => {
  if (props.engine !== 'postgresql' || !db.ListColumnTypes) return
  try { catalog.value = checked(await db.ListColumnTypes(props.connectionID)).types ?? [] }
  catch (reason) { error.value = message(reason) }
})
</script>
<template>
  <label>Type
    <input :value="modelValue.startsWith('@') ? '' : modelValue" :list="listID"  :required="!modelValue.startsWith('@')" placeholder="Type name, with parameters if needed" @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)" />
    <datalist :id="listID">
      <option v-for="type in types" :key="type" :value="type" />
    </datalist>
  </label>
  <label v-if="catalog.length">Type from PostgreSQL catalog
    <select :value="modelValue.startsWith('@') ? modelValue : ''"
      @change="emit('update:modelValue', ($event.target as HTMLSelectElement).value || 'text')">
      <option value="">Choose catalog type</option>
      <option v-for="type in catalog" :key="type.value" :value="type.value">{{ type.label }}</option>
    </select>
  </label>
  <small v-if="error" role="alert">{{ error }}</small>
</template>
