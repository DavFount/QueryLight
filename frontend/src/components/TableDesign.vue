<script setup lang="ts">
import { reactive, ref } from 'vue'
import { db } from '../services/database'
import { application } from '../../wailsjs/go/models'
import ReviewedChange from './ReviewedChange.vue'
import ColumnTypePicker from './ColumnTypePicker.vue'

const props = defineProps<{ connectionID: string; engine: string; schema: string; table: string;
  columns: application.StructureColumn[]; action: string; existing?: string; currentType?: string }>()
const emit = defineEmits<{ close: []; applied: [] }>()
const titles: Record<string, string> = {
  add: 'Add column', rename: 'Rename column', type: 'Change column type', drop: 'Delete column',
  nullable: 'Allow NULL', required: 'Require a value', set_default: 'Set default', drop_default: 'Remove default',
  index: 'Add index', unique: 'Add unique index', primary: 'Set primary key', foreign: 'Add foreign key', check: 'Add check constraint',
}
const multiple = ['index', 'unique', 'primary'].includes(props.action)
const relational = ['foreign', 'check'].includes(props.action)
const selected = ref<string[]>([])
const single = ref(props.columns[0]?.name ?? '')
const reference = reactive({ schema: props.schema, table: '', column: '' })
const comparison = ref('>=')
const checkValue = ref('0')
const column = reactive({ name: '', type: props.currentType || 'text', nullable: true, primaryKey: false, defaultMode: 'none', defaultValue: '' })
const request = () => new application.TableDesignRequest({
  connectionID: props.connectionID, schema: props.schema, table: props.table,
  action: props.action, existing: props.existing ?? '', confirmation: props.action === 'drop' ? props.existing : '',
  column: { ...column }, columns: multiple ? selected.value : relational ? [single.value] : [],
  referenceSchema: reference.schema, referenceTable: reference.table, referenceColumn: reference.column,
  comparison: comparison.value, checkValue: checkValue.value,
})
</script>

<template>
  <ReviewedChange :title="titles[action]" :preview="() => db.PreviewTableDesign(request())" :start="() => db.StartTableDesign(request())"
    :destructive="action === 'drop'" :confirm-name="action === 'drop' ? existing : undefined"
    :review-disabled="multiple && !selected.length" @close="emit('close')" @applied="emit('applied')">
    <p>{{ schema }} / {{ table }}<template v-if="existing"> / {{ existing }}</template></p>
    <label v-if="['add','rename','index','unique','foreign','check'].includes(action)">
      {{ ['index','unique','foreign','check'].includes(action) ? 'Name' : 'New column name' }}
      <input v-model="column.name" required />
    </label>
    <div v-if="multiple" class="column-choices" role="group" aria-label="Columns">
      <p>Select columns in key order.</p>
      <label v-for="item in columns" :key="item.name"><input v-model="selected" type="checkbox" :value="item.name" /> {{ item.name }}</label>
      <p v-if="selected.length">{{ selected.join(' → ') }}</p>
    </div>
    <label v-if="relational">Column <select v-model="single"><option v-for="item in columns" :key="item.name">{{ item.name }}</option></select></label>
    <template v-if="action === 'foreign'">
      <label>Referenced {{ engine === 'postgresql' ? 'schema' : 'database' }} <input v-model="reference.schema" required /></label>
      <label>Referenced table <input v-model="reference.table" required /></label>
      <label>Referenced column <input v-model="reference.column" required /></label>
    </template>
    <template v-if="action === 'check'">
      <label>Comparison <select v-model="comparison">
        <option value=">=">At least</option><option value=">">Greater than</option><option value="<=">At most</option>
        <option value="<">Less than</option><option value="=">Equals</option><option value="<>">Does not equal</option>
      </select></label>
      <label>Number <input v-model="checkValue" inputmode="decimal" required /></label>
    </template>
    <ColumnTypePicker v-if="action === 'add' || action === 'type'" v-model="column.type" :connection-i-d="connectionID" />
    <template v-if="action === 'add'">
      <label><input v-model="column.nullable" type="checkbox" /> Allow NULL</label>
      <label>Default <select v-model="column.defaultMode"><option value="none">None</option><option value="null">NULL</option><option value="value">Literal value</option></select></label>
    </template>
    <label v-if="action === 'set_default' || action === 'add' && column.defaultMode === 'value'">Literal value <input v-model="column.defaultValue" /></label>
    <p v-if="action === 'type'">Changing the type can convert stored values.</p>
    <p v-if="action === 'drop'">This permanently removes the column and its values.</p>
  </ReviewedChange>
</template>
<style scoped>
.column-choices { max-height: 230px; overflow: auto; }
.column-choices label { display: flex; align-items: center; gap: 8px; padding: 4px 0; }
</style>
