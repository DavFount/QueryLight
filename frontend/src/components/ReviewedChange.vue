<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { checked, DatabaseError, db, message } from '../services/database'
import type { application } from '../../wailsjs/go/models'
const props = defineProps<{
  title: string
  preview: () => Promise<application.CreatePreview>
  start: () => Promise<application.ActionReply>
  destructive?: boolean
  reviewDisabled?: boolean
  confirmName?: string
}>()
const emit = defineEmits<{ close: []; applied: [] }>()
const dialog = ref<HTMLDialogElement>()
const sql = ref('')
const confirmation = ref('')
const busy = ref(false)
const error = ref('')
const unknown = ref(false)
onMounted(() => dialog.value?.showModal())

async function review() {
  if (busy.value || props.reviewDisabled) return
  busy.value = true
  error.value = ''
  try { sql.value = checked(await props.preview()).sql }
  catch (reason) { error.value = message(reason) }
  finally { busy.value = false }
}
async function apply() {
  if (busy.value || unknown.value || props.confirmName && confirmation.value !== props.confirmName) return
  busy.value = true
  error.value = ''
  let id = ''
  try {
    id = checked(await props.start()).id
    for (;;) {
      const operation = await db.GetOperation(id)
      if (operation.status === 'running') { await new Promise(resolve => setTimeout(resolve, 180)); continue }
      unknown.value = Boolean(operation.error?.outcomeUnknown || operation.error?.code === 'expired')
      checked(operation)
      if (operation.status !== 'succeeded') throw new Error('The change could not be confirmed.')
      emit('applied')
      return
    }
  } catch (reason) {
    if (!(reason instanceof DatabaseError)) unknown.value = true
    error.value = unknown.value ? 'The change could not be confirmed. Inspect the server before trying again.' : message(reason)
  } finally {
    if (id) await db.ReleaseOperation(id).catch(() => {})
    busy.value = false
  }
}
</script>
<template>
  <dialog ref="dialog" class="confirm-dialog change-dialog" aria-labelledby="change-title" @cancel.prevent="!busy && emit('close')">
    <h2 id="change-title">{{ title }}</h2>
    <form v-if="!sql" @submit.prevent="review">
      <fieldset :disabled="busy"><slot /></fieldset>
      <p v-if="error" class="change-error" role="alert"><strong>Review unavailable</strong><span>{{ error }}</span></p>
      <footer>
        <button type="button" :disabled="busy" @click="emit('close')">Cancel</button>
        <button class="primary" :disabled="busy || reviewDisabled">Review SQL</button>
      </footer>
    </form>
    <template v-else>
      <slot name="review-context" />
      <pre>{{ sql }}</pre>
      <label v-if="confirmName">Type {{ confirmName }} to confirm <input v-model="confirmation" :disabled="busy || unknown" /></label>
      <p v-if="error" class="change-error" role="alert"><strong>{{ unknown ? 'Outcome unknown — inspect before another attempt' : 'Change not applied' }}</strong><span>{{ error }}</span></p>
      <footer>
        <button :disabled="busy" @click="emit('close')">Close</button>
        <button :disabled="busy || unknown" @click="sql = ''; confirmation = ''; error = ''">Back</button>
        <button :class="destructive ? 'danger' : 'primary'" :disabled="busy || unknown || Boolean(confirmName && confirmation !== confirmName)" @click="apply">Apply change</button>
      </footer>
    </template>
  </dialog>
</template>
<style scoped>
.change-dialog { width: min(700px, 90vw); max-height: 80vh; overflow: auto; }
fieldset { border: 0; padding: 0; display: grid; gap: 12px; }
fieldset :deep(label), label { display: grid; gap: 4px; }
footer { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
.change-dialog .change-error { display: grid; gap: 5px; border: 1px solid #df8585; border-left-width: 4px; border-radius: 6px; padding: 12px; color: #f0d4d4; background: #df85850c; }
.change-error strong { color: #ffb4b4; }
</style>
