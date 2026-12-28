import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { MENUS, accelKeys, accelLabel, inWindowMenus, matchesAccel, menuCommands, singleKeyCommands } from './menus'

function key(k: string, code: string, mods: Partial<KeyboardEvent> = {}): KeyboardEvent {
  return { key: k, code, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, ...mods } as KeyboardEvent
}

describe('in-window menus', () => {
  const ids = (desktop: boolean, title: string) =>
    inWindowMenus(desktop).find((m) => m.title === title)!.rows.map((r) => (r === '-' ? '-' : r.id))

  it('gives the desktop app its folder, window and clipboard items', () => {
    expect(ids(true, 'File')).toEqual(expect.arrayContaining(['new-window', 'workspace-open', 'open-recent', 'template-open', 'export-template', 'settings']))
    expect(ids(true, 'File')).not.toContain('install-cli')
    expect(ids(true, 'Edit')).toEqual(expect.arrayContaining(['cut', 'copy', 'paste', 'select-all']))
  })

  it('leaves them out of the web sandbox', () => {
    expect(ids(false, 'File')).not.toContain('workspace-open')
    expect(ids(false, 'File')).not.toContain('export-template')
    expect(ids(false, 'File')).not.toContain('settings')
    expect(ids(false, 'Edit')).not.toContain('paste')
  })

  it('never starts, ends or doubles a separator', () => {
    for (const desktop of [true, false]) for (const m of inWindowMenus(desktop)) {
      const marks = m.rows.map((r) => (r === '-' ? '-' : 'x')).join('')
      expect(marks).not.toMatch(/^-|-$|--/)
    }
  })
})

describe('menus.json', () => {
  it('has the usual menus in order', () => {
    expect(MENUS.map((m) => m.title)).toEqual(['sql.garden', 'File', 'Edit', 'Insert', 'View', 'Window', 'Help'])
  })

  it('uses each command id, accelerator and single key once', () => {
    const items = menuCommands()
    const ids = items.map((i) => i.id)
    expect(new Set(ids).size).toBe(ids.length)
    const accels = items.flatMap((i) => (i.accel ? [i.accel] : []))
    expect(new Set(accels).size).toBe(accels.length)
    const hints = items.flatMap((i) => (i.hint?.length === 1 ? [i.hint.toLowerCase()] : []))
    expect(new Set(hints).size).toBe(hints.length)
  })

  it('gives every item a label or a role', () => {
    for (const m of MENUS) for (const i of m.items ?? []) {
      if (i === '-') continue
      expect(i.label || i.role, JSON.stringify(i)).toBeTruthy()
    }
  })

  it('wires every item to something that runs it', () => {
    const app = readFileSync(resolve(__dirname, '../App.vue'), 'utf8')
    // Go runs these itself (menus.go).
    const inGo = new Set(['install-cli', 'new-window', 'workspace-open-new-window', 'template-open', 'open-recent'])
    for (const item of menuCommands()) {
      if (item.url || inGo.has(item.id!)) continue
      const wired = app.includes(`'${item.id}':`) || app.includes(`commands['${item.id}'] =`)
      expect(wired, `${item.id} has no command in App.vue`).toBe(true)
    }
  })

  it('maps single keys to commands', () => {
    const keys = singleKeyCommands()
    expect(keys.get('q')).toBe('add-query')
    expect(keys.get('f')).toBe('fit-view')
    expect(keys.get('?')).toBe('shortcuts')
  })
})

describe('accelerators', () => {
  it('formats for macOS and elsewhere', () => {
    expect(accelLabel('CmdOrCtrl+Shift+R', true)).toBe('⇧⌘R')
    expect(accelLabel('CmdOrCtrl+OptionOrAlt+Q', true)).toBe('⌥⌘Q')
    expect(accelLabel('CmdOrCtrl+Shift+R', false)).toBe('Ctrl+Shift+R')
    expect(accelKeys('CmdOrCtrl+-', true)).toEqual(['⌘', '−'])
    expect(accelKeys('Backspace', true)).toEqual(['⌫'])
    expect(accelKeys('Shift+Click', true)).toEqual(['Shift', 'Click'])
  })

  it('matches key events', () => {
    expect(matchesAccel(key('r', 'KeyR', { metaKey: true, shiftKey: true }), 'CmdOrCtrl+Shift+R')).toBe(true)
    expect(matchesAccel(key('R', 'KeyR', { metaKey: true, shiftKey: true }), 'CmdOrCtrl+Shift+R')).toBe(true)
    expect(matchesAccel(key('r', 'KeyR', { metaKey: true }), 'CmdOrCtrl+Shift+R')).toBe(false)
    expect(matchesAccel(key('r', 'KeyR', { ctrlKey: true, shiftKey: true }), 'CmdOrCtrl+Shift+R')).toBe(true)
    // ⌥ turns the character into something else on macOS.
    expect(matchesAccel(key('œ', 'KeyQ', { metaKey: true, altKey: true }), 'CmdOrCtrl+OptionOrAlt+Q')).toBe(true)
    expect(matchesAccel(key('q', 'KeyQ', { metaKey: true }), 'CmdOrCtrl+OptionOrAlt+Q')).toBe(false)
    expect(matchesAccel(key('+', 'Equal', { metaKey: true, shiftKey: true }), 'CmdOrCtrl+=')).toBe(true)
    expect(matchesAccel(key('0', 'Digit0', { metaKey: true }), 'CmdOrCtrl+0')).toBe(true)
    expect(matchesAccel(key('t', 'KeyT', { metaKey: true }), 'CmdOrCtrl+Shift+T')).toBe(false)
    expect(matchesAccel(key('t', 'KeyT'), 'CmdOrCtrl+T')).toBe(false)
  })
})
