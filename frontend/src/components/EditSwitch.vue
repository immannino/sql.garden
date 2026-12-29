<script setup lang="ts">
// Read a view, or change it.
defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [on: boolean] }>()
</script>

<template>
  <div class="edit-switch" role="group" aria-label="View or edit">
    <button type="button" :class="{ active: !modelValue }" :aria-pressed="!modelValue" @click="emit('update:modelValue', false)">View</button>
    <button type="button" :class="{ active: modelValue }" :aria-pressed="modelValue" @click="emit('update:modelValue', true)">Edit</button>
  </div>
</template>

<style scoped>
.edit-switch { display: flex; border: 1px solid var(--border); border-radius: 5px; overflow: hidden; background: var(--surface-0); }
button { padding: 3px 11px; font-size: 12px; color: var(--text-muted); background: transparent; border: none; cursor: pointer; }
button:hover { color: var(--text-primary); }
button.active { background: var(--surface-2); color: var(--text-primary); font-weight: 600; }
</style>
