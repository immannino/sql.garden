<script setup lang="ts">
// A yes/no before something is deleted. The delete button has focus, so Enter
// confirms; Escape or a click outside cancels.
import { onMounted, ref } from 'vue'

defineProps<{ title: string; detail: string; confirmLabel?: string }>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()

const yes = ref<HTMLButtonElement | null>(null)
onMounted(() => yes.value?.focus())
</script>

<template>
  <div class="confirm-back" @mousedown.self="emit('cancel')" @keydown.stop @keydown.escape="emit('cancel')">
    <div class="confirm-box" role="alertdialog" aria-modal="true" :aria-label="title">
      <h2>{{ title }}</h2>
      <p>{{ detail }}</p>
      <div class="confirm-actions">
        <button type="button" @click="emit('cancel')">Cancel</button>
        <button ref="yes" type="button" class="danger" @click="emit('confirm')">{{ confirmLabel ?? 'Delete' }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.confirm-back {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgb(0 0 0 / 0.35);
}
.confirm-box {
  width: min(360px, 90vw);
  padding: 18px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-1);
  box-shadow: 0 16px 48px rgb(0 0 0 / 0.3);
}
h2 { margin: 0 0 6px; font-size: 14px; color: var(--text-primary); }
p { margin: 0 0 16px; font-size: 12.5px; color: var(--text-muted); }
.confirm-actions { display: flex; justify-content: flex-end; gap: 8px; }
button {
  font-size: 12px;
  padding: 5px 14px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-primary);
  cursor: pointer;
}
button.danger { background: var(--error, #f85149); border-color: var(--error, #f85149); color: #fff; font-weight: 600; }
button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
</style>
