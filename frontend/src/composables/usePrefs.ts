import { ref, watch } from 'vue'

function getItem(key: string): string | null {
  try { return localStorage.getItem(key) } catch { return null }
}

function setItem(key: string, value: string): void {
  try { localStorage.setItem(key, value) } catch { /* storage full or denied */ }
}

const showGrid = ref<boolean>(getItem('pref:showGrid') !== 'false')

watch(showGrid, (v) => setItem('pref:showGrid', String(v)))

// Explore tabs, on unless switched off. The key is from when they were a beta.
const showExplore = ref<boolean>(getItem('pref:beta:explore') !== 'false')

watch(showExplore, (v) => setItem('pref:beta:explore', String(v)))

// Full-screen query view: share of the split taken by the results pane, per
// orientation (stacked = results at bottom; side = results left or right).
export const RESULTS_SPLIT_DEFAULT = { stacked: 0.42, side: 0.44 } as const

function readSplit(key: 'stacked' | 'side'): number {
  const v = Number(getItem(`pref:resultsSplit:${key}`))
  return v > 0 && v < 1 ? v : RESULTS_SPLIT_DEFAULT[key]
}

const resultsSplit = ref({ stacked: readSplit('stacked'), side: readSplit('side') })

watch(resultsSplit, (v) => {
  setItem('pref:resultsSplit:stacked', String(v.stacked))
  setItem('pref:resultsSplit:side', String(v.side))
}, { deep: true })

export function usePrefs() {
  return { showGrid, resultsSplit, showExplore }
}
