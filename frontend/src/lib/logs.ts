import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api, type LogEvent } from '../api/client'
import type { Tone } from '../components/ui'

export const RECENT_MAX = 200 // largest limit /api/logs/recent allows
const MAX_ROWS = 200

export type Conn = 'connecting' | 'live' | 'reconnecting'

export function statusTone(s: number): Tone {
  if (s >= 500) return 'danger'
  if (s === 429) return 'info'
  if (s >= 400) return 'warning'
  if (s >= 200 && s < 300) return 'success'
  return 'neutral'
}

/**
 * Recent rows plus the live SSE feed. `prefix` limits both to one route (client-side, by the
 * matched route prefix: the logs API has no route filter).
 */
export function useLogStream(prefix?: string) {
  const [rows, setRows] = useState<LogEvent[]>([])
  const [conn, setConn] = useState<Conn>('connecting')
  const [paused, setPaused] = useState(false)
  const pausedRef = useRef(false)
  const prefixRef = useRef(prefix)
  useEffect(() => {
    pausedRef.current = paused
    prefixRef.current = prefix
  }, [paused, prefix])

  const limit = prefix ? RECENT_MAX : 50
  const initial = useQuery({ queryKey: ['recent-logs', limit], queryFn: () => api.recentLogs(limit), refetchOnMount: 'always' })
  const seeded = useRef(false)
  useEffect(() => {
    if (initial.data && !seeded.current) {
      seeded.current = true
      const mine = prefix ? initial.data.logs.filter((l) => l.path_prefix === prefix) : initial.data.logs
      setRows((cur) => [...cur, ...mine].slice(0, MAX_ROWS))
    }
  }, [initial.data, prefix])

  useEffect(() => {
    const es = new EventSource('/api/logs/stream', { withCredentials: true })
    es.onopen = () => setConn('live')
    es.onerror = () => setConn('reconnecting') // EventSource retries by itself
    es.addEventListener('log', (m) => {
      if (pausedRef.current) return
      try {
        const e = JSON.parse((m as MessageEvent).data) as LogEvent
        if (prefixRef.current && e.path_prefix !== prefixRef.current) return
        setRows((cur) => [e, ...cur].slice(0, MAX_ROWS))
      } catch {
        /* ignore malformed frame */
      }
    })
    return () => es.close()
  }, [])

  // The recent window is shared by all routes; when it was full, older rows for this route may exist.
  const windowFull = !!prefix && (initial.data?.logs.length ?? 0) >= RECENT_MAX
  return { rows, conn, paused, setPaused, initial, windowFull }
}
