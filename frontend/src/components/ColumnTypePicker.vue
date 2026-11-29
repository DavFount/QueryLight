<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { checked, db, message } from '../services/database'
import type { application } from '../../wailsjs/go/models'

const props = defineProps<{ connectionID: string; modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const choices = ref<application.ColumnTypeChoice[]>([])
const error = ref('')
const loading = ref(true)
const length = ref('255')
const precision = ref('20')
const scale = ref('6')
const fraction = ref('0')
const members = ref('')
const groups = computed(() => {
  const grouped = new Map<string, application.ColumnTypeChoice[]>()
  for (const choice of choices.value) {
    const group = grouped.get(choice.group) ?? []
    group.push(choice)
    grouped.set(choice.group, group)
  }
  return grouped
})
const base = computed(() => props.modelValue.replace(/\s+unsigned$/, '').split('(')[0])
const selection = computed(() => choices.value.find(choice => choice.value === base.value))
const unsigned = computed(() => /\sunsigned$/.test(props.modelValue))
const canBeUnsigned = computed(() => ['tinyint','smallint','mediumint','integer','bigint','decimal','numeric','float','double','real'].includes(base.value) &&
  choices.value.some(choice => choice.value === 'tinyint'))

function publish(value: string, options = selection.value?.argument, asUnsigned = unsigned.value) {
  let sql = value
  if (options === 'length') sql += `(${length.value})`
  if (options === 'precision') sql += `(${precision.value}, ${scale.value})`
  if (options === 'fraction') sql += `(${fraction.value})`
  if (options === 'members') sql += `(${members.value.split('\n').filter(item => item.length).map(item => "'" + item.replaceAll("'", "''") + "'").join(', ')})`
  emit('update:modelValue', sql + (asUnsigned ? ' unsigned' : ''))
}
function choose(event: Event) {
  const value = (event.target as HTMLSelectElement).value
  const choice = choices.value.find(item => item.value === value)
  if (!choice) return
  length.value = value === 'bit' || value === 'binary' || value === 'char' ? '1' : value === 'vector' ? '128' : '255'
  publish(value, choice.argument, false)
}
function restoreParameters() {
  const existing = props.modelValue.match(/\((\d+)(?:,\s*(\d+))?\)/)
  if (!existing) return
  length.value = precision.value = fraction.value = existing[1]
  if (existing[2]) scale.value = existing[2]
}
onMounted(async () => {
  restoreParameters()
  try { choices.value = checked(await db.ListColumnTypes(props.connectionID)).types ?? [] }
  catch (reason) { error.value = message(reason) }
  finally { loading.value = false }
})
</script>
<template>
  <div class="type-picker">
    <label>Type
      <select :value="selection?.value ?? props.modelValue" :disabled="loading" @change="choose">
        <option v-if="!selection" :value="props.modelValue">{{ loading ? 'Loading types…' : props.modelValue }}</option>
        <optgroup v-for="[group, options] in groups" :key="group" :label="group">
          <option v-for="choice in options" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
        </optgroup>
      </select>
    </label>
    <label v-if="selection?.argument === 'length'"> {{ base === 'vector' ? 'Dimensions' : 'Length' }}
      <input v-model="length" required type="number" min="1" max="999999" @input="event => { length = (event.target as HTMLInputElement).value; publish(base) }" />
    </label>
    <template v-if="selection?.argument === 'precision'">
      <label>Precision <input v-model="precision" required type="number" min="1" max="999999" @input="event => { precision = (event.target as HTMLInputElement).value; publish(base) }" /></label>
      <label>Scale <input v-model="scale" required type="number" min="0" :max="precision" @input="event => { scale = (event.target as HTMLInputElement).value; publish(base) }" /></label>
    </template>
    <label v-if="selection?.argument === 'fraction'">Fractional seconds
      <input v-model="fraction" required type="number" min="0" max="6" @input="event => { fraction = (event.target as HTMLInputElement).value; publish(base) }" />
    </label>
    <label v-if="selection?.argument === 'members'">Values, one per line
      <textarea v-model="members" rows="3" required @input="event => { members = (event.target as HTMLTextAreaElement).value; publish(base) }" />
    </label>
    <label v-if="canBeUnsigned"><input type="checkbox" :checked="unsigned" @change="event => publish(base, selection?.argument, (event.target as HTMLInputElement).checked)" /> Unsigned</label>
    <small v-if="error" role="alert">{{ error }}</small>
  </div>
</template>
<style scoped>
.type-picker { display: flex; align-items: end; flex-wrap: wrap; gap: 10px; }
.type-picker label { display: grid; gap: 4px; }
.type-picker input[type=number] { width: 100px; }
.type-picker select { max-width: 100%; }
</style>
