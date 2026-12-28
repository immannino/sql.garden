// How a chart shows a value: table cells and the number chart's big figure.

import type { TableColumnConfig } from '../stores/schema'

const fixed = (n: number, decimals: number) =>
  n.toLocaleString(undefined, { minimumFractionDigits: decimals, maximumFractionDigits: decimals })

/** 1234567 → 1.2M. */
const short = (n: number, decimals: number) =>
  n.toLocaleString(undefined, { notation: 'compact', maximumFractionDigits: decimals })

function relativeTime(d: Date): string {
  const diff = Date.now() - d.getTime()
  const abs = Math.abs(diff)
  if (abs < 60_000) return 'just now'
  const sign = diff < 0 ? 'in ' : ''
  const suffix = diff < 0 ? '' : ' ago'
  if (abs < 3_600_000)     return `${sign}${Math.round(abs / 60_000)}m${suffix}`
  if (abs < 86_400_000)    return `${sign}${Math.round(abs / 3_600_000)}h${suffix}`
  if (abs < 2_592_000_000) return `${sign}${Math.round(abs / 86_400_000)}d${suffix}`
  return `${sign}${Math.round(abs / 2_592_000_000)}mo${suffix}`
}

export function formatCell(value: unknown, cfg: TableColumnConfig | undefined): string {
  if (value === null || value === undefined) return '—'
  const fmt = cfg?.formatType ?? 'auto'

  if (fmt === 'number' || (fmt === 'auto' && typeof value === 'number')) {
    const n = Number(value)
    if (isNaN(n)) return String(value)
    if (cfg?.compact) return short(n, cfg.decimals ?? 1)
    const dec = cfg?.decimals ?? (fmt === 'number' ? 0 : undefined)
    return dec !== undefined ? fixed(n, dec) : n.toLocaleString()
  }
  if (fmt === 'currency') {
    const n = Number(value); if (isNaN(n)) return String(value)
    const amount = cfg?.compact ? short(Math.abs(n), cfg.decimals ?? 1) : fixed(Math.abs(n), cfg?.decimals ?? 2)
    // The sign goes before the symbol, and not on an amount that rounds to zero.
    return (n < 0 && /[1-9]/.test(amount) ? '-' : '') + (cfg?.currencySymbol ?? '$') + amount
  }
  if (fmt === 'percent') {
    const n = Number(value); if (isNaN(n)) return String(value)
    return fixed(n * 100, cfg?.decimals ?? 1) + '%'
  }
  if (fmt === 'date') {
    const d = value instanceof Date ? value : new Date(String(value))
    if (isNaN(d.getTime())) return String(value)
    switch (cfg?.datePattern ?? 'date') {
      case 'datetime': return d.toLocaleString()
      case 'iso':      return d.toISOString().slice(0, 10)
      case 'us':       return `${String(d.getMonth()+1).padStart(2,'0')}/${String(d.getDate()).padStart(2,'0')}/${d.getFullYear()}`
      case 'eu':       return `${String(d.getDate()).padStart(2,'0')}/${String(d.getMonth()+1).padStart(2,'0')}/${d.getFullYear()}`
      case 'relative': return relativeTime(d)
      default:         return d.toLocaleDateString()
    }
  }
  if (fmt === 'text') return String(value)
  // auto — detect Date objects and ISO-ish strings
  if (value instanceof Date) return value.toLocaleString()
  return String(value)
}

/** A number chart's value. Unformatted, it keeps up to six decimal places. */
export function formatStat(value: number | null, cfg: TableColumnConfig | undefined): string {
  if (value === null) return '—'
  if (!Number.isFinite(value)) return String(value)
  if ((cfg?.formatType ?? 'auto') !== 'auto' || cfg?.compact) return formatCell(value, cfg)
  return value.toLocaleString(undefined, { maximumFractionDigits: 6 })
}
