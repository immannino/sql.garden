/**
 * Fingers on the canvas. One finger pans, two pinch to zoom, and a card moves or
 * resizes by its title bar or edge. A card's contents keep scrolling natively,
 * and a tap is left to the browser, which turns it into a click.
 */
import { onMounted, onUnmounted, type Ref } from 'vue'

export interface TouchCanvas {
  panBy: (dx: number, dy: number) => void
  /** cx and cy are client coordinates. */
  zoomAt: (factor: number, cx: number, cy: number) => void
}

/** Parts of a card that the mouse handlers drag or resize from. */
const HANDLES = '.card-header, .ph-header, .rh-e, .rh-s, .rh-se, .resize-e, .resize-s, .resize-se, .section-card.selected'
const CONTROLS = 'input, textarea, select, button, a, label, .cm-editor, [contenteditable="true"]'
/** How far a finger wanders before it's a drag rather than a tap. */
const SLOP = 6

export type TouchRole = 'pan' | 'handle' | 'native'

/** What a finger that lands on `target` will do once it moves. */
export function touchRole(target: Element, viewport: Element): TouchRole {
  if (target.closest(CONTROLS)) return 'native'
  if (!target.closest('.node-slot')) return 'pan'
  if (target.closest(HANDLES)) return 'handle'
  for (let el: Element | null = target; el && el !== viewport; el = el.parentElement) {
    if (scrolls(el)) return 'native'
  }
  return 'pan'
}

function scrolls(el: Element): boolean {
  const style = getComputedStyle(el)
  const can = (v: string) => v === 'auto' || v === 'scroll'
  return (can(style.overflowY) && el.scrollHeight > el.clientHeight + 1) ||
    (can(style.overflowX) && el.scrollWidth > el.clientWidth + 1)
}

export function useCanvasTouch(viewport: Ref<HTMLElement | null>, canvas: TouchCanvas) {
  let one: { id: number; role: TouchRole; target: Element; x: number; y: number; lastX: number; lastY: number; moved: boolean } | null = null
  let pinch: { distance: number; x: number; y: number } | null = null

  const mouse = (type: string, target: Element, x: number, y: number) =>
    target.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, button: 0, clientX: x, clientY: y }))

  const measure = (a: Touch, b: Touch) => ({
    distance: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY),
    x: (a.clientX + b.clientX) / 2,
    y: (a.clientY + b.clientY) / 2,
  })

  /** Ends a card drag where the finger last was. */
  function release() {
    if (one?.role === 'handle' && one.moved) mouse('mouseup', one.target, one.lastX, one.lastY)
    one = null
  }

  function onStart(e: TouchEvent) {
    if (e.touches.length > 1) {
      release()
      pinch = measure(e.touches[0], e.touches[1])
      e.preventDefault()
      return
    }
    const t = e.touches[0]
    const hit = e.target as Element
    const role = touchRole(hit, viewport.value!)
    // The drag starts from the handle itself: a title bar's name keeps the mouse to itself.
    const target = role === 'handle' ? hit.closest(HANDLES)! : hit
    one = { id: t.identifier, role, target, x: t.clientX, y: t.clientY, lastX: t.clientX, lastY: t.clientY, moved: false }
  }

  function onMove(e: TouchEvent) {
    if (pinch) {
      if (e.touches.length < 2) return
      e.preventDefault()
      const next = measure(e.touches[0], e.touches[1])
      canvas.panBy(next.x - pinch.x, next.y - pinch.y)
      if (pinch.distance > 0) canvas.zoomAt(next.distance / pinch.distance, next.x, next.y)
      pinch = next
      return
    }
    if (!one || one.role === 'native') return
    const t = Array.from(e.touches).find((touch) => touch.identifier === one!.id)
    if (!t) return
    if (!one.moved) {
      if (Math.hypot(t.clientX - one.x, t.clientY - one.y) < SLOP) return
      one.moved = true
      if (one.role === 'handle') mouse('mousedown', one.target, one.x, one.y)
    }
    e.preventDefault()
    if (one.role === 'handle') mouse('mousemove', one.target, t.clientX, t.clientY)
    else canvas.panBy(t.clientX - one.lastX, t.clientY - one.lastY)
    one.lastX = t.clientX
    one.lastY = t.clientY
  }

  function onEnd(e: TouchEvent) {
    // A drag or pinch must not also count as a tap.
    if (pinch || one?.moved) e.preventDefault()
    if (e.touches.length === 0) pinch = null
    if (one && !Array.from(e.touches).some((touch) => touch.identifier === one!.id)) release()
  }

  onMounted(() => {
    const el = viewport.value
    if (!el) return
    el.addEventListener('touchstart', onStart, { passive: false, capture: true })
    el.addEventListener('touchmove', onMove, { passive: false, capture: true })
    el.addEventListener('touchend', onEnd, { capture: true })
    el.addEventListener('touchcancel', onEnd, { capture: true })
  })
  onUnmounted(() => {
    const el = viewport.value
    el?.removeEventListener('touchstart', onStart, { capture: true })
    el?.removeEventListener('touchmove', onMove, { capture: true })
    el?.removeEventListener('touchend', onEnd, { capture: true })
    el?.removeEventListener('touchcancel', onEnd, { capture: true })
  })
}
