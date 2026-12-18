import type { Range, TrafficPoint } from '../api/client'

/** Theme-coloured traffic series. 2xx is the one accent series; the rest use slate, amber and red. */
export const SERIES = [
  { key: 'ok_2xx', label: '2xx', color: 'var(--chart-1)' },
  { key: 'auth_401_403', label: '401/403', color: 'var(--chart-3)' },
  { key: 'limited_429', label: '429', color: 'var(--chart-2)' },
  { key: 'err_5xx', label: '5xx', color: 'var(--chart-4)' },
] as const

export const axis = { fontSize: 11, fill: 'var(--fg-muted)', fontFamily: 'var(--font-mono)' }
export const tooltipStyle = {
  contentStyle: { background: 'var(--surface)', border: '1px solid var(--border)', borderRadius: 6, boxShadow: 'var(--shadow-md)', fontSize: 12, color: 'var(--fg)', fontFamily: 'var(--font-sans)' },
  labelStyle: { color: 'var(--fg-muted)', marginBottom: 4, fontFamily: 'var(--font-mono)', fontSize: 11 },
  itemStyle: { color: 'var(--fg)', padding: 0 },
  cursor: { stroke: 'var(--border-strong)', strokeDasharray: '3 3' },
}
export const legend = { iconType: 'square' as const, iconSize: 8, wrapperStyle: { fontSize: 12, color: 'var(--fg-muted)', paddingTop: 8 } }

export function fmtTime(iso: string, range: Range) {
  const d = new Date(iso)
  return range === '7d'
    ? d.toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit' })
    : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

export function sumTraffic(points: TrafficPoint[]) {
  const t = { ok_2xx: 0, auth_401_403: 0, limited_429: 0, err_5xx: 0, total: 0 }
  for (const p of points) {
    t.ok_2xx += p.ok_2xx ?? 0
    t.auth_401_403 += p.auth_401_403 ?? 0
    t.limited_429 += p.limited_429 ?? 0
    t.err_5xx += p.err_5xx ?? 0
  }
  t.total = t.ok_2xx + t.auth_401_403 + t.limited_429 + t.err_5xx
  return t
}

