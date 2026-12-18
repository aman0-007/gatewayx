import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api, type Range, type Route } from '../api/client'
import { sumTraffic } from '../lib/chart'
import { TrafficChart, TrafficTotals } from './charts'
import { Badge, Card, CardHeader, EmptyState, ErrorState, Skeleton, Stat, Tabs } from './ui'

const RANGES: { value: Range; label: string }[] = [{ value: '1h', label: '1h' }, { value: '24h', label: '24h' }, { value: '7d', label: '7d' }]
const pct = (n: number) => `${(n * 100).toFixed(n > 0 && n < 0.001 ? 2 : 1)}%`

/** Settings summary, traffic and estimated latency for one route. Lazy-loaded with recharts. */
export default function RouteOverview({ route }: { route: Route }) {
  const [range, setRange] = useState<Range>('24h')
  const opts = { refetchInterval: 10_000, placeholderData: (p: unknown) => p } as const
  const traffic = useQuery({ queryKey: ['traffic', range, route.id], queryFn: () => api.traffic(range, route.id), ...opts })
  // The latency endpoint has no route filter: pick this route's row.
  const latency = useQuery({ queryKey: ['latency', range], queryFn: () => api.latency(range), ...opts })
  const points = traffic.data?.points ?? []
  const t = sumTraffic(points)
  const lat = latency.data?.routes?.find((r) => r.route_id === route.id)

  const settings: [string, string][] = [
    ['Target', route.target_url],
    ['Timeout', `${route.timeout_ms.toLocaleString()} ms`],
    ['Rate limit', `${route.rate_limit_rpm.toLocaleString()} / min per key`],
    ['Cache TTL', route.cache_ttl_sec ? `${route.cache_ttl_sec} s` : 'Off'],
    ['Max concurrent', route.max_concurrent.toLocaleString()],
  ]

  return (
    <div className="space-y-6">
      <Card>
        <dl className="grid sm:grid-cols-2 lg:grid-cols-5">
          {settings.map(([k, v], i) => (
            <div key={k} className={`min-w-0 border-border px-4 py-3 ${i > 0 ? 'border-t sm:border-t-0' : ''} ${i % 2 === 1 ? 'sm:border-l' : ''} ${i >= 2 ? 'sm:border-t lg:border-t-0' : ''} ${i > 0 ? 'lg:border-l' : ''}`}>
              <dt className="font-mono text-[11px] tracking-wider text-muted uppercase">{k}</dt>
              <dd className={`mt-1 truncate text-sm ${k === 'Target' ? 'font-mono text-xs' : 'num'}`} title={v}>{v}</dd>
            </div>
          ))}
        </dl>
      </Card>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-xl font-medium">Traffic</h2>
        <Tabs<Range> label="Time range" value={range} onChange={setRange} items={RANGES} />
      </div>

      {traffic.isPending ? (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4" role="status" aria-label="Loading stats">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-[88px]" />)}</div>
      ) : traffic.error ? (
        <ErrorState message={traffic.error.message} onRetry={() => traffic.refetch()} />
      ) : (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Stat label="Requests" value={t.total.toLocaleString()} hint={`last ${range}`} />
          <Stat label="5xx errors" value={t.total ? pct(t.err_5xx / t.total) : '0%'} hint={`${t.err_5xx.toLocaleString()} responses`} tone={t.err_5xx ? 'danger' : undefined} />
          <Stat label="Rate limited" value={t.limited_429.toLocaleString()} hint="429 responses" tone={t.limited_429 ? 'warning' : undefined} />
          <Stat label="Auth refused" value={t.auth_401_403.toLocaleString()} hint="401 and 403" />
        </div>
      )}

      <Card>
        <CardHeader title="Requests by status" subtitle="Stacked per interval. Other 4xx answers are not counted here." />
        <div className="space-y-4 p-4">
          {traffic.isPending ? <Skeleton className="h-56 w-full" /> : traffic.error ? null : points.length === 0 ? (
            <EmptyState title="No traffic in this range. Send a request from the Test tab." />
          ) : (
            <>
              <TrafficChart points={points} range={range} height="h-56" />
              <TrafficTotals points={points} />
            </>
          )}
        </div>
      </Card>

      <Card>
        <CardHeader title="Latency" subtitle="Interpolated from a histogram, so treat these as estimates." actions={<Badge tone="neutral">Estimated</Badge>} />
        <div className="p-4">
          {latency.isPending ? <Skeleton className="h-16 w-full" /> : latency.error ? (
            <ErrorState message={latency.error.message} onRetry={() => latency.refetch()} compact />
          ) : !lat ? (
            <p className="text-sm text-muted">No latency data for this route in the last {range}.</p>
          ) : (
            <dl className="grid grid-cols-3 gap-3">
              {([['p50', lat.p50_ms], ['p95', lat.p95_ms], ['p99', lat.p99_ms]] as const).map(([k, v]) => (
                <div key={k}>
                  <dt className="font-mono text-[11px] tracking-wider text-muted uppercase">{k} (est.)</dt>
                  <dd className="num mt-1 text-xl font-medium">{Math.round(v ?? 0).toLocaleString()} <span className="text-sm text-muted">ms</span></dd>
                </div>
              ))}
            </dl>
          )}
        </div>
      </Card>
    </div>
  )
}
