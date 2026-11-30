<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
withDefaults(defineProps<{ title: string; body: string; acceptLabel?: string; destructive?: boolean; busy?: boolean; error?: string }>(), {
  acceptLabel: 'Continue',
  destructive: true,
  busy: false,
  error: '',
})
const emit = defineEmits<{ (event: 'cancel'): void; (event: 'accept'): void }>()
const dialog = ref<HTMLDialogElement>()
const titleID = useId()
onMounted(() => dialog.value?.showModal())
</script>
<template>
  <dialog
    ref="dialog"
    class="confirm-dialog"
    :aria-labelledby="titleID"
    @cancel.prevent="!busy && emit('cancel')"
  >
    <h2 :id="titleID">{{ title }}</h2>
    <p>{{ body }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="form-actions">
      <button autofocus :disabled="busy" @click="emit('cancel')">Keep working</button
      ><button :class="{ danger: destructive }" :disabled="busy" @click="emit('accept')">{{ busy ? 'Closing…' : acceptLabel }}</button>
    </div>
  </dialog>
</template>
<style scoped>
dialog {
  color: inherit;
}
dialog::backdrop {
  background: #080e16ba;
  backdrop-filter: blur(3px);
}
</style>
