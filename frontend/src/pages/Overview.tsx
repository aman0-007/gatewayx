import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, type Range } from '../api/client'
import { Empty, ErrorBox, Spinner } from '../components/ui'

const RANGES: Range[] = ['1h', '24h', '7d']
const POLL = 10_000

const SERIES = [
  { key: 'ok_2xx', label: '2xx', color: '#16a34a' },
  { key: 'auth_401_403', label: '401/403', color: '#d97706' },
  { key: 'limited_429', label: '429', color: '#ea580c' },
  { key: 'err_5xx', label: '5xx', color: '#dc2626' },
] as const

const pct = (n: number) => `${(n * 100).toFixed(n > 0 && n < 0.001 ? 2 : 1)}%`

function Card({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg bg-white p-4 shadow-sm ring-1 ring-slate-200">
      <div className="text-xs text-slate-500">{label}</div>
      <div className="mt-1 text-2xl font-semibold text-slate-900">{value}</div>
    </div>
  )
}

function fmtTime(iso: string, range: Range) {
  const d = new Date(iso)
  return range === '7d'
    ? d.toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit' })
    : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

export default function Overview() {
  const [range, setRange] = useState<Range>('1h')
  const opts = { refetchInterval: POLL, placeholderData: (p: unknown) => p } as const
  const overview = useQuery({ queryKey: ['overview', range], queryFn: () => api.overview(range), ...opts })
  const traffic = useQuery({ queryKey: ['traffic', range], queryFn: () => api.traffic(range), ...opts })
  const latency = useQuery({ queryKey: ['latency', range], queryFn: () => api.latency(range), ...opts })

  const o = overview.data
  const points = traffic.data?.points ?? []
  const routes = latency.data?.routes ?? []

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-xl font-semibold text-slate-900">Overview</h1>
        <div role="group" aria-label="Time range" className="inline-flex overflow-hidden rounded-md ring-1 ring-slate-300">
          {RANGES.map((r) => (
            <button
              key={r}
              onClick={() => setRange(r)}
              aria-pressed={range === r}
              className={`px-3 py-1.5 text-sm font-medium ${range === r ? 'bg-indigo-600 text-white' : 'bg-white text-slate-600 hover:bg-slate-50'}`}
            >
              {r}
            </button>
          ))}
        </div>
      </div>

      {overview.isPending ? (
        <Spinner />
      ) : overview.error ? (
        <ErrorBox message={overview.error.message} onRetry={() => overview.refetch()} />
      ) : (
        o && (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
            <Card label="Requests" value={o.total_requests?.toLocaleString() ?? '0'} />
            <Card label="Error rate (5xx)" value={pct(o.error_rate ?? 0)} />
            <Card label="Cache hit ratio" value={pct(o.cache_hit_ratio ?? 0)} />
            <Card label="Rate limited (429)" value={(o.limited_429 ?? 0).toLocaleString()} />
            <Card label="Active routes" value={String(o.active_routes ?? 0)} />
            <Card label="Active keys" value={String(o.active_keys ?? 0)} />
          </div>
        )
      )}

      <section className="rounded-lg bg-white p-4 shadow-sm ring-1 ring-slate-200">
        <h2 className="mb-3 text-sm font-semibold text-slate-700">Traffic by status</h2>
        {traffic.isPending ? (
          <Spinner />
        ) : traffic.error ? (
          <ErrorBox message={traffic.error.message} onRetry={() => traffic.refetch()} />
        ) : points.length === 0 ? (
          <Empty title="No traffic in this range" hint="Send a request through the gateway and it shows up here within seconds." />
        ) : (
          <div className="h-64 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={points} margin={{ top: 4, right: 8, left: -12, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
                <XAxis dataKey="time" tickFormatter={(v: string) => fmtTime(v, range)} fontSize={11} minTickGap={32} />
                <YAxis allowDecimals={false} fontSize={11} />
                <Tooltip labelFormatter={(v) => fmtTime(String(v), range)} />
                <Legend wrapperStyle={{ fontSize: 12 }} />
                {SERIES.map((s) => (
                  <Area key={s.key} type="monotone" dataKey={s.key} name={s.label} stackId="1" stroke={s.color} fill={s.color} fillOpacity={0.6} />
                ))}
              </AreaChart>
            </ResponsiveContainer>
          </div>
        )}
      </section>

      <section className="rounded-lg bg-white p-4 shadow-sm ring-1 ring-slate-200">
        <h2 className="text-sm font-semibold text-slate-700">Latency per route <span className="font-normal text-slate-500">(estimated, from a histogram)</span></h2>
        {latency.isPending ? (
          <Spinner />
        ) : latency.error ? (
          <ErrorBox message={latency.error.message} onRetry={() => latency.refetch()} />
        ) : routes.length === 0 ? (
          <div className="mt-3"><Empty title="No latency data yet" hint="Percentiles appear once a route has served traffic." /></div>
        ) : (
          <>
            <div className="mt-3 overflow-x-auto">
              <table className="w-full min-w-[420px] text-left text-sm">
                <thead className="text-xs text-slate-500">
                  <tr>
                    <th className="py-1 pr-3 font-medium">Route</th>
                    <th className="py-1 pr-3 text-right font-medium">Requests</th>
                    <th className="py-1 pr-3 text-right font-medium">p50 (est.)</th>
                    <th className="py-1 pr-3 text-right font-medium">p95 (est.)</th>
                    <th className="py-1 text-right font-medium">p99 (est.)</th>
                  </tr>
                </thead>
                <tbody>
                  {routes.map((r) => (
                    <tr key={r.route_id} className="border-t border-slate-100">
                      <td className="py-1.5 pr-3 font-mono">{r.path_prefix}</td>
                      <td className="py-1.5 pr-3 text-right">{r.requests?.toLocaleString()}</td>
                      <td className="py-1.5 pr-3 text-right">{r.p50_ms} ms</td>
                      <td className="py-1.5 pr-3 text-right">{r.p95_ms} ms</td>
                      <td className="py-1.5 text-right">{r.p99_ms} ms</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="mt-4 h-56 w-full" aria-label="Estimated latency percentiles per route">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={routes} margin={{ top: 4, right: 8, left: -12, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
                  <XAxis dataKey="path_prefix" fontSize={11} />
                  <YAxis fontSize={11} unit=" ms" />
                  <Tooltip />
                  <Legend wrapperStyle={{ fontSize: 12 }} />
                  <Bar dataKey="p50_ms" name="p50 (est.)" fill="#6366f1" />
                  <Bar dataKey="p95_ms" name="p95 (est.)" fill="#0ea5e9" />
                  <Bar dataKey="p99_ms" name="p99 (est.)" fill="#0f766e" />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </>
        )}
      </section>
    </div>
  )
}
