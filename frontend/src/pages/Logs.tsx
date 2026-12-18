import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Pause, Play, ScrollText, ShieldBan } from 'lucide-react'
import { api, type LogEvent } from '../api/client'
import { relTime, useNow } from '../lib/format'
import { Badge, Button, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton, cx, type Tone } from '../components/ui'

const MAX_ROWS = 200

type Conn = 'connecting' | 'live' | 'reconnecting'

function statusTone(s: number): Tone {
  if (s >= 500) return 'danger'
  if (s === 429) return 'info'
  if (s >= 400) return 'warning'
  if (s >= 200 && s < 300) return 'success'
  return 'neutral'
}

const methodCls: Record<string, string> = {
  GET: 'text-info', POST: 'text-success', PUT: 'text-warning', PATCH: 'text-warning', DELETE: 'text-danger',
}
const Method = ({ m }: { m: string }) => (
  <span className={cx('inline-block w-14 shrink-0 font-mono text-xs font-semibold', methodCls[m] ?? 'text-muted')}>{m}</span>
)

function TopIps() {
  const q = useQuery({ queryKey: ['top-ips'], queryFn: () => api.topLimitedIps('24h'), refetchInterval: 10_000 })
  return (
    <Card>
      <CardHeader title="Top rate-limited IPs" subtitle="Last 24 hours" />
      <div className="p-4">
        {q.isPending ? (
          <div className="space-y-2" role="status" aria-label="Loading"><Skeleton className="h-5" /><Skeleton className="h-5" /></div>
        ) : q.error ? (
          <ErrorState message={q.error.message} onRetry={() => q.refetch()} compact />
        ) : !q.data?.ips?.length ? (
          <p className="flex items-center gap-2 text-sm text-muted"><ShieldBan className="size-4 text-subtle" aria-hidden /> No rate-limited clients.</p>
        ) : (
          <ul className="grid gap-x-8 gap-y-1 sm:grid-cols-2">
            {q.data.ips.map((i) => (
              <li key={i.ip} className="flex items-center justify-between gap-2 py-1 text-sm">
                <span className="truncate font-mono text-xs">{i.ip}</span>
                <Badge tone="info" className="num">{i.count?.toLocaleString()} × 429</Badge>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Card>
  )
}

export default function LogsPage() {
  const [rows, setRows] = useState<LogEvent[]>([])
  const [conn, setConn] = useState<Conn>('connecting')
  const [paused, setPaused] = useState(false)
  const pausedRef = useRef(false)
  const now = useNow(5_000)
  useEffect(() => {
    pausedRef.current = paused
  }, [paused])

  const initial = useQuery({ queryKey: ['recent-logs'], queryFn: () => api.recentLogs(50), refetchOnMount: 'always' })
  const seeded = useRef(false)
  useEffect(() => {
    if (initial.data && !seeded.current) {
      seeded.current = true
      setRows((cur) => [...cur, ...initial.data.logs].slice(0, MAX_ROWS))
    }
  }, [initial.data])

  useEffect(() => {
    const es = new EventSource('/api/logs/stream', { withCredentials: true })
    es.onopen = () => setConn('live')
    es.onerror = () => setConn('reconnecting') // EventSource retries by itself
    es.addEventListener('log', (m) => {
      if (pausedRef.current) return
      try {
        const e = JSON.parse((m as MessageEvent).data) as LogEvent
        setRows((cur) => [e, ...cur].slice(0, MAX_ROWS))
      } catch {
        /* ignore malformed frame */
      }
    })
    return () => es.close()
  }, [])

  const live = conn === 'live' && !paused
  const label = paused ? 'Paused' : conn === 'live' ? 'Live' : conn === 'reconnecting' ? 'Reconnecting…' : 'Connecting…'

  return (
    <div className="space-y-4">
      <PageHeader
        title="Live Logs"
        subtitle="Requests through your routes, newest first."
        actions={
          <>
            <span role="status" className="inline-flex items-center gap-2 rounded-full border border-border bg-surface px-3 py-1.5 text-xs font-medium text-muted">
              <span className={cx('size-2 rounded-full', live ? 'anim-pulse-dot bg-success' : conn === 'reconnecting' ? 'bg-warning' : 'bg-subtle')} aria-hidden />
              {label}
            </span>
            <Button variant="secondary" icon={paused ? <Play className="size-4" aria-hidden /> : <Pause className="size-4" aria-hidden />} onClick={() => setPaused(!paused)}>
              {paused ? 'Resume' : 'Pause'}
            </Button>
          </>
        }
      />

      {conn === 'reconnecting' && (
        <div role="alert" className="rounded-lg border border-warning/40 bg-warning-soft p-3 text-sm text-warning">
          The live stream dropped. Reconnecting automatically; some requests may be missing.
        </div>
      )}

      <TopIps />

      {initial.isPending ? (
        <div className="space-y-2" role="status" aria-label="Loading logs">{Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-10" />)}</div>
      ) : initial.error ? (
        <ErrorState message={initial.error.message} onRetry={() => initial.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState icon={ScrollText} title="No requests yet" hint="New requests through your routes appear here as they happen." />
      ) : (
        <Card className="overflow-hidden">
          <ul className="divide-y divide-border font-mono text-xs" aria-label="Request log">
            {rows.map((r, i) => (
              <li key={`${r.request_id}-${i}`} className="px-3 py-2 hover:bg-surface-2/50 sm:px-4">
                <div className="flex items-center gap-2 sm:gap-3">
                  <Badge tone={statusTone(r.status)} mono className="num w-12 shrink-0 justify-center">{r.status}</Badge>
                  <Method m={r.method} />
                  <span className="min-w-0 flex-1 truncate" title={r.path}>{r.path}</span>
                  {r.cache_hit && <Badge tone="accent">HIT</Badge>}
                  <span className="num hidden shrink-0 text-muted sm:inline">{r.latency_ms} ms</span>
                  <span className="hidden shrink-0 text-subtle lg:inline">{r.client_ip}</span>
                  <time dateTime={r.time} title={new Date(r.time).toLocaleString()} className="hidden w-20 shrink-0 text-right font-sans text-subtle sm:inline">{relTime(r.time, now)}</time>
                </div>
                <div className="mt-1 flex items-center gap-2 pl-0.5 text-subtle sm:hidden">
                  <span className="num">{r.latency_ms} ms</span>·<span>{r.client_ip}</span>·<time dateTime={r.time} className="font-sans">{relTime(r.time, now)}</time>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  )
}
