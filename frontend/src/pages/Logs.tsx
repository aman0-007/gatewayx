import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api, type LogEvent } from '../api/client'
import { Button, Empty, ErrorBox, Spinner } from '../components/ui'

const MAX_ROWS = 200

type Conn = 'connecting' | 'live' | 'reconnecting'

function statusCls(s: number) {
  if (s >= 500) return 'bg-red-100 text-red-700'
  if (s === 429) return 'bg-orange-100 text-orange-700'
  if (s >= 400) return 'bg-amber-100 text-amber-700'
  if (s >= 200 && s < 300) return 'bg-green-100 text-green-700'
  return 'bg-slate-100 text-slate-600'
}

function TopIps() {
  const q = useQuery({ queryKey: ['top-ips'], queryFn: () => api.topLimitedIps('24h'), refetchInterval: 10_000 })
  return (
    <section className="rounded-lg bg-white p-4 shadow-sm ring-1 ring-slate-200">
      <h2 className="text-sm font-semibold text-slate-700">Top rate-limited IPs <span className="font-normal text-slate-500">(24h)</span></h2>
      {q.isPending ? (
        <Spinner />
      ) : q.error ? (
        <div className="mt-2"><ErrorBox message={q.error.message} onRetry={() => q.refetch()} /></div>
      ) : !q.data?.ips?.length ? (
        <p className="mt-2 text-sm text-slate-500">No rate-limited clients.</p>
      ) : (
        <ul className="mt-2 space-y-1 text-sm">
          {q.data.ips.map((i) => (
            <li key={i.ip} className="flex justify-between gap-2">
              <span className="font-mono">{i.ip}</span>
              <span className="text-orange-700">{i.count?.toLocaleString()}×429</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

export default function LogsPage() {
  const [rows, setRows] = useState<LogEvent[]>([])
  const [conn, setConn] = useState<Conn>('connecting')
  const [paused, setPaused] = useState(false)
  const pausedRef = useRef(false)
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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <h1 className="text-xl font-semibold text-slate-900">Live Logs</h1>
          <span
            role="status"
            className={`rounded-full px-2 py-0.5 text-xs font-medium ${conn === 'live' ? 'bg-green-100 text-green-700' : 'bg-amber-100 text-amber-700'}`}
          >
            {conn === 'live' ? (paused ? 'Paused' : 'Live') : conn === 'reconnecting' ? 'Reconnecting…' : 'Connecting…'}
          </span>
        </div>
        <Button variant="secondary" onClick={() => setPaused(!paused)}>
          {paused ? 'Resume' : 'Pause'}
        </Button>
      </div>

      {conn === 'reconnecting' && (
        <div role="alert" className="rounded-md border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800">
          The live stream dropped. Reconnecting automatically; some requests may be missing.
        </div>
      )}

      <TopIps />

      {initial.isPending ? (
        <Spinner />
      ) : initial.error ? (
        <ErrorBox message={initial.error.message} onRetry={() => initial.refetch()} />
      ) : rows.length === 0 ? (
        <Empty title="No requests yet" hint="New requests through your routes appear here as they happen." />
      ) : (
        <div className="overflow-x-auto rounded-lg bg-white shadow-sm ring-1 ring-slate-200">
          <table className="w-full min-w-[640px] text-left text-sm">
            <thead className="bg-slate-50 text-xs text-slate-500">
              <tr>
                <th className="px-3 py-2 font-medium">Time</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 font-medium">Request</th>
                <th className="px-3 py-2 text-right font-medium">ms</th>
                <th className="px-3 py-2 font-medium">Client IP</th>
                <th className="px-3 py-2 font-medium">Request ID</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={`${r.request_id}-${i}`} className="border-t border-slate-100">
                  <td className="whitespace-nowrap px-3 py-1.5 text-slate-500">{new Date(r.time).toLocaleTimeString()}</td>
                  <td className="px-3 py-1.5">
                    <span className={`rounded px-1.5 py-0.5 text-xs font-medium ${statusCls(r.status)}`}>{r.status}</span>
                  </td>
                  <td className="max-w-[260px] truncate px-3 py-1.5 font-mono text-xs" title={r.path}>
                    {r.method} {r.path}
                    {r.cache_hit && <span className="ml-1 text-indigo-600">HIT</span>}
                  </td>
                  <td className="px-3 py-1.5 text-right">{r.latency_ms}</td>
                  <td className="px-3 py-1.5 font-mono text-xs">{r.client_ip}</td>
                  <td className="px-3 py-1.5 font-mono text-xs text-slate-500">{r.request_id}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
