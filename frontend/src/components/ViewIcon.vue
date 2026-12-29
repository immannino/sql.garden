<script setup lang="ts">
// The mark for each kind of view.
defineProps<{ kind?: 'document' | 'dashboard' }>()
</script>

<template>
  <svg class="view-icon" viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round">
    <path v-if="kind === 'dashboard'" d="M1.5 1.5h4v5h-4zM7.5 1.5h3v3h-3zM7.5 6.5h3v4h-3zM1.5 8.5h4v2h-4z" />
    <template v-else><path d="M2.5 1.5h5l2 2v7h-7z" /><path d="M4 5h4M4 7h4M4 9h2.5" /></template>
  </svg>
</template>

<style scoped>
.view-icon { flex-shrink: 0; }
</style>
