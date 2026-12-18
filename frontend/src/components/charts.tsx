import { Area, AreaChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { Range, TrafficPoint } from '../api/client'
import { axis, fmtTime, legend, SERIES, sumTraffic, tooltipStyle } from '../lib/chart'

export function TrafficChart({ points, range, height = 'h-64' }: { points: TrafficPoint[]; range: Range; height?: string }) {
  return (
    <div className={`${height} w-full`} role="img" aria-label="Stacked area chart of requests by status class over time. Totals are listed beside the chart.">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={points} margin={{ top: 4, right: 8, left: -16, bottom: 0 }}>
          <CartesianGrid vertical={false} stroke="var(--chart-grid)" />
          <XAxis dataKey="time" tickFormatter={(v: string) => fmtTime(v, range)} tick={axis} minTickGap={48} tickLine={false} axisLine={{ stroke: 'var(--border)' }} />
          <YAxis allowDecimals={false} tick={axis} tickLine={false} axisLine={false} />
          <Tooltip {...tooltipStyle} labelFormatter={(v) => fmtTime(String(v), range)} />
          <Legend {...legend} />
          {SERIES.map((s) => (
            <Area key={s.key} type="monotone" dataKey={s.key} name={s.label} stackId="1" stroke={s.color} strokeWidth={1.5} fill={s.color} fillOpacity={0.14} isAnimationActive={false} />
          ))}
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Totals per status class, as text next to the chart (so colour is never the only cue). */
export function TrafficTotals({ points }: { points: TrafficPoint[] }) {
  const t = sumTraffic(points)
  return (
    <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm sm:grid-cols-4">
      {SERIES.map((s) => (
        <div key={s.key} className="flex items-center gap-2">
          <span className="size-2 shrink-0" style={{ background: s.color }} aria-hidden />
          <dt className="font-mono text-xs text-muted">{s.label}</dt>
          <dd className="num ml-auto font-medium sm:ml-0">{t[s.key].toLocaleString()}</dd>
        </div>
      ))}
    </dl>
  )
}
