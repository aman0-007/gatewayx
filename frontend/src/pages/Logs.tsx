import { useEffect } from 'react'
import { markLogsSeen } from '../lib/onboarding'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api } from '../api/client'
import { LogList, ReconnectBanner, StreamControls } from '../components/LogList'
import { buttonClass, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../components/ui'
import { useLogStream } from '../lib/logs'

function TopIps() {
  const q = useQuery({ queryKey: ['top-ips'], queryFn: () => api.topLimitedIps('24h'), refetchInterval: 10_000 })
  return (
    <Card>
      <CardHeader title="Rate-limited IPs" subtitle="Clients that got the most 429s in the last 24 hours (from sampled logs)" />
      <div className="p-4">
        {q.isPending ? (
          <div className="space-y-2" role="status" aria-label="Loading"><Skeleton className="h-5" /><Skeleton className="h-5" /></div>
        ) : q.error ? (
          <ErrorState message={q.error.message} onRetry={() => q.refetch()} compact />
        ) : !q.data?.ips?.length ? (
          <p className="text-sm text-muted">No client has been rate limited in the last 24 hours.</p>
        ) : (
          <ol className="grid gap-x-8 sm:grid-cols-2">
            {q.data.ips.map((i) => (
              <li key={i.ip} className="flex min-h-9 items-center justify-between gap-2 border-b border-border text-sm">
                <span className="truncate font-mono text-xs">{i.ip}</span>
                <span className="num font-mono text-xs text-muted">{i.count?.toLocaleString()} × 429</span>
              </li>
            ))}
          </ol>
        )}
      </div>
    </Card>
  )
}

export default function LogsPage() {
  const { rows, conn, paused, setPaused, initial } = useLogStream()
  const any = rows.length > 0
  useEffect(() => {
    if (any) markLogsSeen()
  }, [any])
  return (
    <div className="space-y-5">
      <PageHeader eyebrow="Live logs" title="Requests, as they happen" subtitle="Every request through your routes, newest first. Query strings are never logged."
        actions={<StreamControls conn={conn} paused={paused} onToggle={() => setPaused(!paused)} />} />
      {conn === 'reconnecting' && <ReconnectBanner />}
      {initial.isPending ? (
        <div className="space-y-2" role="status" aria-label="Loading logs">{Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-10" />)}</div>
      ) : initial.error ? (
        <ErrorState message={initial.error.message} onRetry={() => initial.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="No requests yet. Send one from a route's Test tab and it appears here." action={<Link to="/app/routes" className={buttonClass('secondary')}>Open routes</Link>} />
      ) : (
        <LogList rows={rows} />
      )}
      <TopIps />
    </div>
  )
}
