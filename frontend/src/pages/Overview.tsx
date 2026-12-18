import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, type Range } from '../api/client'
import { TrafficChart, TrafficTotals } from '../components/charts'
import { OnboardingCard } from '../components/Onboarding'
import { PathChip } from '../components/RouteForm'
import { Badge, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton, Stat, Table, Tabs, Td, Th } from '../components/ui'
import { axis, legend, tooltipStyle } from '../lib/chart'

const RANGES: { value: Range; label: string }[] = [
  { value: '1h', label: '1h' },
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
]
const POLL = 10_000
const pct = (n: number) => `${(n * 100).toFixed(n > 0 && n < 0.001 ? 2 : 1)}%`

export default function Overview() {
  const [range, setRange] = useState<Range>('1h')
  const opts = { refetchInterval: POLL, placeholderData: (p: unknown) => p } as const
  const overview = useQuery({ queryKey: ['overview', range], queryFn: () => api.overview(range), ...opts })
  const traffic = useQuery({ queryKey: ['traffic', range], queryFn: () => api.traffic(range), ...opts })
  const latency = useQuery({ queryKey: ['latency', range], queryFn: () => api.latency(range), ...opts })

  const o = overview.data
  const points = traffic.data?.points ?? []
  const routes = latency.data?.routes ?? []
  const errRate = o?.error_rate ?? 0

  return (
    <div className="space-y-6">
      <OnboardingCard />
      <PageHeader eyebrow="Overview" title="How your gateway is doing" subtitle="Traffic, errors and latency across all your routes. Refreshes every 10 seconds."
        actions={<Tabs<Range> label="Time range" value={range} onChange={setRange} items={RANGES} />} />

      {overview.isPending ? (
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6" role="status" aria-label="Loading stats">
          {Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-[92px]" />)}
        </div>
      ) : overview.error ? (
        <ErrorState message={overview.error.message} onRetry={() => overview.refetch()} />
      ) : (
        o && (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
            <Stat label="Requests" value={(o.total_requests ?? 0).toLocaleString()} hint={`last ${range}`} />
            <Stat label="Error rate" value={pct(errRate)} tone={errRate > 0.05 ? 'danger' : errRate > 0.01 ? 'warning' : undefined}
              hint={errRate > 0.05 ? '5xx · high' : errRate > 0.01 ? '5xx · elevated' : '5xx · normal'} />
            <Stat label="Cache hits" value={pct(o.cache_hit_ratio ?? 0)} hint="of all requests" />
            <Stat label="Rate limited" value={(o.limited_429 ?? 0).toLocaleString()} hint="429 responses" tone={(o.limited_429 ?? 0) > 0 ? 'warning' : undefined} />
            <Stat label="Active routes" value={String(o.active_routes ?? 0)} />
            <Stat label="Active keys" value={String(o.active_keys ?? 0)} />
          </div>
        )
      )}

      <Card>
        <CardHeader title="Requests by status" subtitle="Stacked per interval, by response class" />
        <div className="space-y-4 p-4">
          {traffic.isPending ? (
            <Skeleton className="h-64 w-full" />
          ) : traffic.error ? (
            <ErrorState message={traffic.error.message} onRetry={() => traffic.refetch()} />
          ) : points.length === 0 ? (
            <EmptyState title="No traffic in this range yet. Requests appear here within seconds." action={<Link to="/app/getting-started" className="text-sm text-accent-text underline">See how to send one</Link>} />
          ) : (
            <>
              <TrafficChart points={points} range={range} />
              <TrafficTotals points={points} />
            </>
          )}
        </div>
      </Card>

      <Card>
        <CardHeader title="Latency per route" subtitle="Interpolated from a histogram, so treat these as estimates." actions={<Badge tone="neutral">Estimated</Badge>} />
        {latency.isPending ? (
          <div className="p-4"><Skeleton className="h-40 w-full" /></div>
        ) : latency.error ? (
          <div className="p-4"><ErrorState message={latency.error.message} onRetry={() => latency.refetch()} /></div>
        ) : routes.length === 0 ? (
          <div className="p-4"><p className="text-sm text-muted">Percentiles appear once a route has served traffic in this range.</p></div>
        ) : (
          <>
            <Table caption="Estimated latency percentiles per route">
              <thead>
                <tr>
                  <Th>Route</Th>
                  <Th className="text-right">Requests</Th>
                  <Th className="text-right">p50 est.</Th>
                  <Th className="text-right">p95 est.</Th>
                  <Th className="text-right">p99 est.</Th>
                </tr>
              </thead>
              <tbody>
                {routes.map((r) => (
                  <tr key={r.route_id}>
                    <Td><Link to={`/app/routes/${r.route_id}/overview`} className="hover:underline"><PathChip path={r.path_prefix ?? ''} /></Link></Td>
                    <Td className="num text-right">{r.requests?.toLocaleString()}</Td>
                    <Td className="num text-right">{Math.round(r.p50_ms ?? 0)} ms</Td>
                    <Td className="num text-right">{Math.round(r.p95_ms ?? 0)} ms</Td>
                    <Td className="num text-right">{Math.round(r.p99_ms ?? 0)} ms</Td>
                  </tr>
                ))}
              </tbody>
            </Table>
            <div className="h-56 w-full p-4" role="img" aria-label="Bar chart of the estimated latency percentiles listed in the table above">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={routes} margin={{ top: 4, right: 8, left: -12, bottom: 0 }}>
                  <CartesianGrid vertical={false} stroke="var(--chart-grid)" />
                  <XAxis dataKey="path_prefix" tick={axis} tickLine={false} axisLine={{ stroke: 'var(--border)' }} />
                  <YAxis tick={axis} unit=" ms" tickLine={false} axisLine={false} />
                  <Tooltip {...tooltipStyle} cursor={{ fill: 'var(--surface-2)' }} formatter={(v) => `${Math.round(Number(v))} ms`} />
                  <Legend {...legend} />
                  <Bar dataKey="p50_ms" name="p50 (est.)" fill="var(--chart-2)" radius={[2, 2, 0, 0]} isAnimationActive={false} />
                  <Bar dataKey="p95_ms" name="p95 (est.)" fill="var(--chart-1)" radius={[2, 2, 0, 0]} isAnimationActive={false} />
                  <Bar dataKey="p99_ms" name="p99 (est.)" fill="var(--chart-3)" radius={[2, 2, 0, 0]} isAnimationActive={false} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </>
        )}
      </Card>
    </div>
  )
}
