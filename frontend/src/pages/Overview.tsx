import { useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Activity, AlertTriangle, DatabaseZap, Gauge, KeyRound, Route as RouteIcon, type LucideIcon } from 'lucide-react'
import { api, type Range } from '../api/client'
import { Badge, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton, Table, Tabs, Td, Th, type Tone } from '../components/ui'

const RANGES: { value: Range; label: string }[] = [
  { value: '1h', label: '1h' },
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
]
const POLL = 10_000

const SERIES = [
  { key: 'ok_2xx', label: '2xx', color: 'var(--success)' },
  { key: 'auth_401_403', label: '401/403', color: 'var(--chart-3)' },
  { key: 'limited_429', label: '429', color: 'var(--info)' },
  { key: 'err_5xx', label: '5xx', color: 'var(--danger)' },
] as const

const pct = (n: number) => `${(n * 100).toFixed(n > 0 && n < 0.001 ? 2 : 1)}%`
const axis = { fontSize: 11, fill: 'var(--fg-subtle)' }
const tooltipStyle = {
  contentStyle: { background: 'var(--surface)', border: '1px solid var(--border)', borderRadius: 8, boxShadow: 'var(--shadow-md)', fontSize: 12, color: 'var(--fg)' },
  labelStyle: { color: 'var(--fg-muted)', marginBottom: 4 },
  itemStyle: { color: 'var(--fg)', padding: 0 },
  cursor: { stroke: 'var(--border-strong)', fill: 'var(--surface-2)', fillOpacity: 0.6 },
}

function Stat({ icon: I, label, value, tone = 'neutral', note }: { icon: LucideIcon; label: string; value: string; tone?: Tone; note?: ReactNode }) {
  const iconCls = { neutral: 'bg-surface-2 text-muted', accent: 'bg-accent-soft text-accent-soft-fg', success: 'bg-success-soft text-success', warning: 'bg-warning-soft text-warning', danger: 'bg-danger-soft text-danger', info: 'bg-info-soft text-info' }[tone]
  return (
    <Card className="p-4">
      <div className="flex items-center justify-between">
        <span className="text-xs font-medium text-subtle">{label}</span>
        <span className={`grid size-8 place-items-center rounded-md ${iconCls}`}><I className="size-4" aria-hidden /></span>
      </div>
      <div className="num mt-2 text-2xl font-semibold tracking-tight">{value}</div>
      {note && <div className="mt-1 text-xs text-subtle">{note}</div>}
    </Card>
  )
}

function fmtTime(iso: string, range: Range) {
  const d = new Date(iso)
  return range === '7d'
    ? d.toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit' })
    : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

const ChartSkeleton = ({ h = 'h-64' }: { h?: string }) => <Skeleton className={`${h} w-full`} />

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
      <PageHeader title="Overview" subtitle="Traffic, errors and latency across your routes." actions={<Tabs<Range> label="Time range" value={range} onChange={setRange} items={RANGES} />} />

      {overview.isPending ? (
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6" role="status" aria-label="Loading stats">
          {Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-[104px]" />)}
        </div>
      ) : overview.error ? (
        <ErrorState message={overview.error.message} onRetry={() => overview.refetch()} />
      ) : (
        o && (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
            <Stat icon={Activity} tone="accent" label="Requests" value={o.total_requests?.toLocaleString() ?? '0'} note={`last ${range}`} />
            <Stat icon={AlertTriangle} tone={errRate > 0.05 ? 'danger' : errRate > 0.01 ? 'warning' : 'success'} label="Error rate (5xx)" value={pct(errRate)} note={errRate > 0.05 ? 'High' : errRate > 0.01 ? 'Elevated' : 'Healthy'} />
            <Stat icon={DatabaseZap} tone="info" label="Cache hit ratio" value={pct(o.cache_hit_ratio ?? 0)} />
            <Stat icon={Gauge} tone={(o.limited_429 ?? 0) > 0 ? 'warning' : 'neutral'} label="Rate limited (429)" value={(o.limited_429 ?? 0).toLocaleString()} />
            <Stat icon={RouteIcon} label="Active routes" value={String(o.active_routes ?? 0)} />
            <Stat icon={KeyRound} label="Active keys" value={String(o.active_keys ?? 0)} />
          </div>
        )
      )}

      <Card>
        <CardHeader title="Traffic by status" subtitle="Requests per interval, stacked by response class" />
        <div className="p-4">
          {traffic.isPending ? (
            <ChartSkeleton />
          ) : traffic.error ? (
            <ErrorState message={traffic.error.message} onRetry={() => traffic.refetch()} />
          ) : points.length === 0 ? (
            <EmptyState icon={Activity} title="No traffic in this range" hint="Send a request through the gateway and it shows up here within seconds." />
          ) : (
            <div className="h-64 w-full" role="img" aria-label="Stacked area chart of requests by status class over time">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={points} margin={{ top: 4, right: 8, left: -16, bottom: 0 }}>
                  <CartesianGrid vertical={false} stroke="var(--chart-grid)" />
                  <XAxis dataKey="time" tickFormatter={(v: string) => fmtTime(v, range)} {...axis} minTickGap={40} tickLine={false} axisLine={{ stroke: 'var(--border)' }} />
                  <YAxis allowDecimals={false} {...axis} tickLine={false} axisLine={false} />
                  <Tooltip {...tooltipStyle} labelFormatter={(v) => fmtTime(String(v), range)} />
                  <Legend iconType="circle" iconSize={8} wrapperStyle={{ fontSize: 12, color: 'var(--fg-muted)' }} />
                  {SERIES.map((s) => (
                    <Area key={s.key} type="monotone" dataKey={s.key} name={s.label} stackId="1" stroke={s.color} strokeWidth={1.5} fill={s.color} fillOpacity={0.22} />
                  ))}
                </AreaChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>
      </Card>

      <Card>
        <CardHeader title="Latency per route" subtitle="Percentiles are interpolated from a histogram" actions={<Badge tone="warning">Estimated</Badge>} />
        {latency.isPending ? (
          <div className="p-4"><ChartSkeleton h="h-40" /></div>
        ) : latency.error ? (
          <div className="p-4"><ErrorState message={latency.error.message} onRetry={() => latency.refetch()} /></div>
        ) : routes.length === 0 ? (
          <div className="p-4"><EmptyState icon={Gauge} title="No latency data yet" hint="Percentiles appear once a route has served traffic." /></div>
        ) : (
          <>
            <Table caption="Estimated latency percentiles per route">
              <thead>
                <tr>
                  <Th>Route</Th>
                  <Th className="text-right">Requests</Th>
                  <Th className="text-right">p50 <span className="font-normal normal-case">(est.)</span></Th>
                  <Th className="text-right">p95 <span className="font-normal normal-case">(est.)</span></Th>
                  <Th className="text-right">p99 <span className="font-normal normal-case">(est.)</span></Th>
                </tr>
              </thead>
              <tbody>
                {routes.map((r) => (
                  <tr key={r.route_id}>
                    <Td><code className="rounded bg-surface-2 px-1.5 py-0.5 font-mono text-xs">{r.path_prefix}</code></Td>
                    <Td className="num text-right">{r.requests?.toLocaleString()}</Td>
                    <Td className="num text-right">{r.p50_ms} ms</Td>
                    <Td className="num text-right">{r.p95_ms} ms</Td>
                    <Td className="num text-right">{r.p99_ms} ms</Td>
                  </tr>
                ))}
              </tbody>
            </Table>
            <div className="h-56 w-full p-4" role="img" aria-label="Bar chart of estimated latency percentiles per route">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={routes} margin={{ top: 4, right: 8, left: -12, bottom: 0 }}>
                  <CartesianGrid vertical={false} stroke="var(--chart-grid)" />
                  <XAxis dataKey="path_prefix" {...axis} tickLine={false} axisLine={{ stroke: 'var(--border)' }} />
                  <YAxis {...axis} unit=" ms" tickLine={false} axisLine={false} />
                  <Tooltip {...tooltipStyle} />
                  <Legend iconType="circle" iconSize={8} wrapperStyle={{ fontSize: 12, color: 'var(--fg-muted)' }} />
                  <Bar dataKey="p50_ms" name="p50 (est.)" fill="var(--chart-1)" radius={[4, 4, 0, 0]} />
                  <Bar dataKey="p95_ms" name="p95 (est.)" fill="var(--chart-2)" radius={[4, 4, 0, 0]} />
                  <Bar dataKey="p99_ms" name="p99 (est.)" fill="var(--chart-3)" radius={[4, 4, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </>
        )}
      </Card>
    </div>
  )
}
