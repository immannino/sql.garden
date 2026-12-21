<script setup lang="ts">
// The app's menus and shortcuts, read from the same file the app builds its
// menu bar from, so this page can't fall behind the app. It reads only the
// JSON: the docs build doesn't install the frontend's packages.
import spec from '../../../frontend/src/lib/menus.json'

interface MenuItem { id?: string; label?: string; accel?: string; hint?: string; role?: string; desktop?: boolean }
interface Menu { title: string; mac?: boolean; role?: string; items?: Array<MenuItem | '-'> }
const MENUS = spec.menus as Menu[]
const CANVAS_SHORTCUTS = spec.canvas as Array<{ keys: string; label: string }>

// An accelerator as macOS shows it: 'CmdOrCtrl+Shift+R' → '⇧⌘R'.
function accelLabel(accel: string, _mac = true): string {
  if (/Click|Drag/.test(accel)) return accel.replace('+', ' + ')
  const parts = accel.split('+')
  let key = parts.pop() ?? ''
  if (key === '' && accel.endsWith('+')) key = '+'
  const names: Record<string, string> = { Backspace: '⌫', Escape: 'Esc', Enter: '↵', '-': '−' }
  const name = names[key] ?? (key.length === 1 ? key.toUpperCase() : key)
  return (parts.includes('OptionOrAlt') ? '⌥' : '') + (parts.includes('Shift') ? '⇧' : '') + (parts.includes('CmdOrCtrl') ? '⌘' : '') + name
}

const ROLE_LABELS: Record<string, string> = {
  about: 'About sql.garden', services: 'Services', hide: 'Hide sql.garden', 'hide-others': 'Hide Others',
  unhide: 'Show All', quit: 'Quit sql.garden', cut: 'Cut', copy: 'Copy', paste: 'Paste', 'select-all': 'Select All',
}
const ROLE_KEYS: Record<string, string> = {
  hide: 'CmdOrCtrl+H', quit: 'CmdOrCtrl+Q', cut: 'CmdOrCtrl+X', copy: 'CmdOrCtrl+C', paste: 'CmdOrCtrl+V', 'select-all': 'CmdOrCtrl+A',
}

function keys(it: MenuItem): string {
  const out: string[] = []
  if (it.hint) out.push(it.hint.length === 1 ? it.hint.toUpperCase() : accelLabel(it.hint, true))
  const accel = it.accel ?? (it.role ? ROLE_KEYS[it.role] : undefined)
  if (accel) out.push(accelLabel(accel, true))
  return out.join(' or ')
}

const menus = MENUS.filter((m) => !m.role).map((m) => ({
  title: m.title,
  mac: !!m.mac,
  rows: (m.items ?? []).filter((it): it is MenuItem => it !== '-').map((it) => ({
    label: it.label ?? ROLE_LABELS[it.role ?? ''] ?? it.role,
    keys: keys(it),
    desktop: !!it.desktop || !!it.role || !!m.mac,
  })),
}))
const canvas = CANVAS_SHORTCUTS.map((c) => ({ label: c.label, keys: accelLabel(c.keys, true) }))
</script>

<template>
  <div>
    <template v-for="m in menus" :key="m.title">
      <h3 :id="m.title.toLowerCase().replace('.', '')">{{ m.mac ? 'sql.garden (app menu, macOS)' : m.title }}</h3>
      <table>
        <thead><tr><th>Item</th><th>Shortcut</th><th>Web sandbox</th></tr></thead>
        <tbody>
          <tr v-for="r in m.rows" :key="r.label">
            <td>{{ r.label }}</td>
            <td><kbd v-if="r.keys">{{ r.keys }}</kbd></td>
            <td>{{ r.desktop ? 'Desktop only' : 'Yes' }}</td>
          </tr>
        </tbody>
      </table>
    </template>
    <h3 id="on-the-canvas">On the canvas</h3>
    <table>
      <thead><tr><th>Action</th><th>Shortcut</th></tr></thead>
      <tbody>
        <tr v-for="r in canvas" :key="r.label">
          <td>{{ r.label }}</td>
          <td><kbd>{{ r.keys }}</kbd></td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
