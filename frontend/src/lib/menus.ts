// The app's menus and shortcuts, read from menus.json. The desktop menu bar
// (app.go), the web sandbox's in-window menu bar, the keyboard handler, the
// Help panel and the docs' shortcut page all come from that one file.
import spec from './menus.json'

export interface MenuItem {
  /** Command id: the desktop menu emits `menu:<id>`; App.vue's commands run it. */
  id?: string
  label?: string
  /** A real accelerator: shown in the menu and bound to the key. Wails syntax. */
  accel?: string
  /** A key shown next to the item but not bound by the menu (single keys, Backspace). */
  hint?: string
  /** A platform item (Cut, Copy, Quit…). Desktop only. */
  role?: string
  /** Only in the desktop app (workspace folders, windows, the CLI). */
  desktop?: boolean
  /** Opens this address. */
  url?: string
}

export interface Menu {
  title: string
  /** Only in the macOS app menu. */
  mac?: boolean
  role?: string
  items?: Array<MenuItem | '-'>
}

export interface CanvasShortcut { keys: string; label: string }

export const MENUS = spec.menus as Menu[]
export const CANVAS_SHORTCUTS = spec.canvas as CanvasShortcut[]

export const IS_MAC = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent)

export type MenuRow = MenuItem | '-'

/** Platform items the in-window menu draws itself, with the keys the webview gives them. */
const ROLE_ITEMS: Record<string, MenuItem> = {
  'cut':        { id: 'cut', label: 'Cut', hint: 'CmdOrCtrl+X' },
  'copy':       { id: 'copy', label: 'Copy', hint: 'CmdOrCtrl+C' },
  'paste':      { id: 'paste', label: 'Paste', hint: 'CmdOrCtrl+V' },
  'select-all': { id: 'select-all', label: 'Select All', hint: 'CmdOrCtrl+A' },
}

/**
 * The menus drawn in the window: in the web sandbox, and in the desktop app
 * where there is no system menu bar (Windows and Linux). The desktop app gets
 * the folder and window items too, and the macOS app menu's Settings at the
 * end of File. The command line tool installer is macOS only.
 */
export function inWindowMenus(desktop: boolean): { title: string; rows: MenuRow[] }[] {
  const appItems = desktop
    ? MENUS.filter((m) => m.mac).flatMap((m) => m.items ?? [])
        .filter((i): i is MenuItem => i !== '-' && !!i.id && i.id !== 'install-cli')
    : []
  return MENUS.filter((m) => !m.mac && !m.role).map((m) => {
    const rows: MenuRow[] = []
    const items = m.title === 'File' && appItems.length ? [...(m.items ?? []), '-' as const, ...appItems] : (m.items ?? [])
    for (const it of items) {
      if (it === '-') {
        if (rows.length && rows[rows.length - 1] !== '-') rows.push('-')
      } else if (it.role) {
        if (desktop && ROLE_ITEMS[it.role]) rows.push(ROLE_ITEMS[it.role])
      } else if (it.id && (desktop || !it.desktop)) {
        rows.push(it)
      }
    }
    while (rows[rows.length - 1] === '-') rows.pop()
    return { title: m.title, rows }
  }).filter((m) => m.rows.length)
}

/** Every item with a command id, across all menus. */
export function menuCommands(): MenuItem[] {
  return MENUS.flatMap((m) => (m.items ?? []).filter((i): i is MenuItem => i !== '-' && !!i.id))
}

interface Combo { mod: boolean; shift: boolean; alt: boolean; key: string }

function parse(accel: string): Combo {
  const parts = accel.split('+')
  // "CmdOrCtrl+=" and "CmdOrCtrl+-" end in a key that isn't a separator.
  let key = parts.pop() ?? ''
  if (key === '' && accel.endsWith('+')) key = '+'
  const c: Combo = { mod: false, shift: false, alt: false, key: key.toLowerCase() }
  for (const p of parts) {
    if (p === 'CmdOrCtrl') c.mod = true
    else if (p === 'Shift') c.shift = true
    else if (p === 'OptionOrAlt') c.alt = true
  }
  return c
}

const KEY_NAMES: Record<string, [mac: string, other: string]> = {
  backspace: ['⌫', 'Backspace'],
  escape: ['Esc', 'Esc'],
  enter: ['↵', 'Enter'],
  '-': ['−', '−'],
}

/** What the system calls showing a folder in its file manager. */
export function revealLabel(platform = typeof navigator !== 'undefined' ? navigator.platform || navigator.userAgent : ''): string {
  if (/Mac/.test(platform)) return 'Reveal in Finder'
  return /Win/.test(platform) ? 'Show in Explorer' : 'Show in file manager'
}

/** Display keys for an accelerator, e.g. ['⇧', '⌘', 'R'] or ['Ctrl', 'Shift', 'R']. */
export function accelKeys(accel: string, mac = IS_MAC): string[] {
  // Non-key gestures ("Shift+Click", "Space+Drag") read as written.
  if (/Click|Drag/.test(accel)) return accel.split('+')
  const c = parse(accel)
  const name = KEY_NAMES[c.key]?.[mac ? 0 : 1] ?? (c.key.length === 1 ? c.key.toUpperCase() : c.key[0].toUpperCase() + c.key.slice(1))
  if (mac) return [...(c.alt ? ['⌥'] : []), ...(c.shift ? ['⇧'] : []), ...(c.mod ? ['⌘'] : []), name]
  return [...(c.mod ? ['Ctrl'] : []), ...(c.alt ? ['Alt'] : []), ...(c.shift ? ['Shift'] : []), name]
}

/** An accelerator as one label: '⇧⌘R' on macOS, 'Ctrl+Shift+R' elsewhere. */
export function accelLabel(accel: string, mac = IS_MAC): string {
  return accelKeys(accel, mac).join(mac ? '' : '+')
}

/** Whether a keydown matches an accelerator. */
export function matchesAccel(e: KeyboardEvent, accel: string): boolean {
  const c = parse(accel)
  if (!c.mod) return false
  if (!(e.metaKey || e.ctrlKey) || e.altKey !== c.alt) return false
  // ⌥ changes e.key on macOS (⌥⌘Q gives 'œ'), so compare the physical key too.
  const key = e.key.toLowerCase()
  const code = e.code.startsWith('Key') ? e.code.slice(3).toLowerCase()
    : e.code.startsWith('Digit') ? e.code.slice(5) : ''
  const sameKey = key === c.key || code === c.key ||
    (c.key === '=' && (key === '+' || e.code === 'Equal')) ||
    (c.key === '-' && e.code === 'Minus') ||
    (c.key === '/' && e.code === 'Slash') ||
    (c.key === ',' && e.code === 'Comma')
  if (!sameKey) return false
  // Shift is significant except where it is how you type the key ('+').
  return e.shiftKey === c.shift || (c.key === '=' && key === '+')
}

/** The single-key shortcuts: the hint of each command whose hint is one key. */
export function singleKeyCommands(): Map<string, string> {
  const out = new Map<string, string>()
  for (const item of menuCommands()) {
    if (item.hint && item.hint.length === 1) out.set(item.hint.toLowerCase(), item.id!)
  }
  return out
}
