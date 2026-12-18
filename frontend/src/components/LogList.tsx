import { Pause, Play } from 'lucide-react'
import type { LogEvent } from '../api/client'
import { relTime, useNow } from '../lib/format'
import { statusTone, type Conn } from '../lib/logs'
import { Badge, Button, Card, cx } from './ui'

const methodCls: Record<string, string> = {
  GET: 'text-info', POST: 'text-success', PUT: 'text-warning', PATCH: 'text-warning', DELETE: 'text-danger',
}

export function MethodTag({ m }: { m: string }) {
  return <span className={cx('inline-block w-14 shrink-0 font-mono text-xs font-medium', methodCls[m] ?? 'text-muted')}>{m}</span>
}

export function StatusChip({ s }: { s: number }) {
  return <Badge tone={statusTone(s)} mono className="num w-12 shrink-0 justify-center">{s}</Badge>
}

export function StreamControls({ conn, paused, onToggle }: { conn: Conn; paused: boolean; onToggle: () => void }) {
  const live = conn === 'live' && !paused
  const label = paused ? 'Paused' : conn === 'live' ? 'Live' : conn === 'reconnecting' ? 'Reconnecting…' : 'Connecting…'
  return (
    <div className="flex items-center gap-2">
      <span role="status" className="inline-flex min-h-8 items-center gap-2 rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-muted">
        <span className={cx('size-2 rounded-full', live ? 'anim-pulse-dot bg-success' : conn === 'reconnecting' ? 'bg-warning' : 'bg-border-strong')} aria-hidden />
        {label}
      </span>
      <Button variant="secondary" size="sm" icon={paused ? <Play className="size-3.5" strokeWidth={1.5} aria-hidden /> : <Pause className="size-3.5" strokeWidth={1.5} aria-hidden />} onClick={onToggle}>
        {paused ? 'Resume' : 'Pause'}
      </Button>
    </div>
  )
}

export function ReconnectBanner() {
  return (
    <div role="alert" className="rounded-md border border-warning/40 bg-warning-soft p-3 text-sm text-warning">
      The live stream dropped. It reconnects by itself, but requests sent meanwhile may be missing.
    </div>
  )
}

export function LogList({ rows, showRequestId }: { rows: LogEvent[]; showRequestId?: boolean }) {
  const now = useNow(5_000)
  return (
    <Card className="overflow-hidden">
      <ul className="divide-y divide-border font-mono text-xs" aria-label="Request log">
        {rows.map((r, i) => (
          <li key={`${r.request_id}-${i}`} className="px-3 py-2.5 hover:bg-surface-2/60 sm:px-4">
            <div className="flex items-center gap-2 sm:gap-3">
              <StatusChip s={r.status} />
              <MethodTag m={r.method} />
              <span className="min-w-0 flex-1 truncate" title={r.path}>{r.path}</span>
              {r.cache_hit && <Badge tone="accent">HIT</Badge>}
              <span className="num hidden w-16 shrink-0 text-right text-muted sm:inline">{r.latency_ms} ms</span>
              {showRequestId
                ? <span className="hidden w-40 shrink-0 truncate text-muted lg:inline" title={r.request_id}>{r.request_id}</span>
                : <span className="hidden w-28 shrink-0 truncate text-muted lg:inline">{r.client_ip}</span>}
              <time dateTime={r.time} title={new Date(r.time).toLocaleString()} className="hidden w-16 shrink-0 text-right text-muted sm:inline">{relTime(r.time, now)}</time>
            </div>
            <div className="mt-1 flex min-w-0 items-center gap-2 text-muted sm:hidden">
              <span className="num">{r.latency_ms} ms</span>·<time dateTime={r.time}>{relTime(r.time, now)}</time>·
              <span className="truncate">{showRequestId ? r.request_id : r.client_ip}</span>
            </div>
          </li>
        ))}
      </ul>
    </Card>
  )
}
