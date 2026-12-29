// A button that asks before it acts: the first press arms it and gives it the
// focus, so a second press or Enter does it, and Escape backs out.

import { getCurrentInstance, onUnmounted, ref } from 'vue'

export function useTwoStep(run: () => void) {
  const armed = ref(false)
  let timer: ReturnType<typeof setTimeout> | null = null

  function disarm() {
    armed.value = false
    if (timer) clearTimeout(timer)
    timer = null
  }

  function press(e: MouseEvent) {
    if (armed.value) {
      disarm()
      run()
      return
    }
    armed.value = true
    timer = setTimeout(disarm, 4000)
    ;(e.currentTarget as HTMLElement | null)?.focus()
  }

  if (getCurrentInstance()) onUnmounted(disarm)

  return { armed, press, disarm }
}
