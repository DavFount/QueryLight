<script setup lang="ts">
import { reactive, ref } from 'vue'
import { db } from '../services/database'
import { application } from '../../wailsjs/go/models'
import ReviewedChange from './ReviewedChange.vue'
import ColumnTypePicker from './ColumnTypePicker.vue'
const props = defineProps<{ connectionID: string; engine: string; schema: string; table: string; columns: application.TableColumn[] }>()
const emit = defineEmits<{ close: []; applied: [] }>()
const action = ref('add')
const existing = ref(props.columns[0]?.name ?? '')
const column = reactive({ name: '', type: 'text', nullable: true, primaryKey: false, defaultMode: 'none', defaultValue: '' })
const request = () => new application.TableDesignRequest({
  connectionID: props.connectionID, schema: props.schema, table: props.table,
  action: action.value, existing: existing.value, confirmation: action.value === 'drop' ? existing.value : '',
  column: { ...column },
})
</script>
<template>
  <ReviewedChange title="Edit table" :preview="() => db.PreviewTableDesign(request())" :start="() => db.StartTableDesign(request())"
    :destructive="action === 'drop'" :confirm-name="action === 'drop' ? existing : undefined"
    @close="emit('close')" @applied="emit('applied')">
    <p>{{ schema }} / {{ table }}</p>
    <label>Change <select v-model="action">
      <option value="add">Add column</option><option value="rename">Rename column</option><option value="drop">Drop column</option>
      <option value="type">Change column type</option><option value="nullable">Allow NULL</option><option value="required">Require a value</option>
      <option value="set_default">Set literal default</option><option value="drop_default">Remove default</option>
      <option value="index">Add index</option><option value="unique">Add unique index</option><option value="primary">Add primary key</option>
    </select></label>
    <label v-if="action !== 'add'">Column <select v-model="existing"><option v-for="item in columns" :key="item.name" :value="item.name">{{ item.name }} · {{ item.dataType }}</option></select></label>
    <label v-if="['add','rename','index','unique'].includes(action)">{{ ['index','unique'].includes(action) ? 'Index name' : 'New column name' }} <input v-model="column.name" required /></label>
    <template v-if="action === 'add' || action === 'type'">
      <ColumnTypePicker v-model="column.type" list-i-d="edit-column-type" :connection-i-d="connectionID" :engine="engine" />
    </template>
    <template v-if="action === 'add'">
      <label><input v-model="column.nullable" type="checkbox" /> Allow NULL</label>
      <label>Default <select v-model="column.defaultMode"><option value="none">None</option><option value="null">NULL</option><option value="value">Literal value</option></select></label>
          </template>
    <label v-if="action === 'set_default' || action === 'add' && column.defaultMode === 'value'">Literal value <input v-model="column.defaultValue" /></label>
    <p v-if="action === 'type'">Changing the type can convert stored values. Review the definition before applying.</p>
    <p v-if="action === 'drop'">The selected column and its values will be permanently removed.</p>
  </ReviewedChange>
</template>
