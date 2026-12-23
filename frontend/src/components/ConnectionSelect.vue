<script setup lang="ts">
// "Run against": the connected database a card's SQL runs in. Hidden until
// there's a connection to choose, or the card already names one.
import { computed, onMounted } from 'vue'
import AppSelect from './AppSelect.vue'
import { useTables } from '../composables/useTables'
import { connectionKey, connectionLabel, type Connection } from '../lib/connection'
import { IS_DESKTOP } from '../lib/env'

const props = defineProps<{ value?: Connection; disabled?: boolean }>()
const emit = defineEmits<{ change: [connection: Connection | undefined] }>()
const { targets, refresh } = useTables()

const missing = computed(() => !!props.value && !targets.value.some((t) => connectionKey(t) === connectionKey(props.value)))
function choose(e: Event) {
  const [catalog, schema] = (e.target as HTMLSelectElement).value.split('\n')
  emit('change', catalog ? { catalog, schema } : undefined)
}
onMounted(() => { if (IS_DESKTOP) refresh() })
</script>

<template>
  <span v-if="value || (IS_DESKTOP && targets.length)" class="connection-select" @mousedown.stop @click.stop @pointerenter="IS_DESKTOP && refresh()">
    <AppSelect :value="connectionKey(value)" :disabled="disabled || !IS_DESKTOP" aria-label="Run against" title="Where this SQL runs" @change="choose">
      <option value="">Canvas</option>
      <option v-if="missing" :value="connectionKey(value)">{{ connectionLabel(value!) }} (not connected)</option>
      <option v-for="t in targets" :key="connectionKey(t)" :value="connectionKey(t)">{{ connectionLabel(t) }}</option>
    </AppSelect>
  </span>
</template>

<style scoped>
.connection-select { display: inline-flex; min-width: 0; max-width: 180px; }
.connection-select > * { min-width: 0; }
</style>
