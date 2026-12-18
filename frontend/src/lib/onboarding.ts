import { useCallback, useState, useSyncExternalStore } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'

const DISMISS_KEY = 'gwx_onboarding_dismissed' // the only onboarding value kept in localStorage

// "Saw the logs" is kept in memory only (this tab), so nothing else is persisted.
let logsSeen = false
const listeners = new Set<() => void>()
export function markLogsSeen() {
  if (logsSeen) return
  logsSeen = true
  listeners.forEach((l) => l())
}
const subscribe = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}

export type Step = { n: number; title: string; text: string; done: boolean; to: string; cta: string }

/** Onboarding progress, derived only from existing API data. */
export function useOnboarding() {
  const seen = useSyncExternalStore(subscribe, () => logsSeen)
  const [dismissed, setDismissed] = useState(() => {
    try { return localStorage.getItem(DISMISS_KEY) === '1' } catch { return false }
  })
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const hasRoute = !!routes.data?.length
  const overview = useQuery({
    queryKey: ['overview', '7d'],
    queryFn: () => api.overview('7d'),
    enabled: hasRoute,
    // Poll while waiting for the first key or request.
    refetchInterval: (q) => ((q.state.data?.total_requests ?? 0) > 0 ? false : 5_000),
  })
  const first = routes.data?.[0]
  const hasKey = (overview.data?.active_keys ?? 0) > 0
  const hasTraffic = (overview.data?.total_requests ?? 0) > 0
  const base = first ? `/app/routes/${first.id}` : '/app/routes'

  const steps: Step[] = [
    { n: 1, title: 'Create a route', text: 'Tell the gateway which path to accept and which backend serves it.', done: hasRoute, to: '/app/routes', cta: 'Create a route' },
    { n: 2, title: 'Create an API key', text: 'Keys belong to a route. You see the full key once, so copy it somewhere safe.', done: hasKey, to: `${base}/keys`, cta: 'Create a key' },
    { n: 3, title: 'Send a first request', text: 'Use the Test tab in the browser, or the curl below with your key.', done: hasTraffic, to: `${base}/test`, cta: 'Open the Test tab' },
    { n: 4, title: 'Find it in the logs', text: 'Every request shows up with its status, latency and request ID.', done: hasTraffic && seen, to: `${base}/logs`, cta: 'Open the logs' },
  ]
  const doneCount = steps.filter((s) => s.done).length
  const dismiss = useCallback(() => {
    try { localStorage.setItem(DISMISS_KEY, '1') } catch { /* private mode: dismiss for this session only */ }
    setDismissed(true)
  }, [])

  return {
    steps,
    doneCount,
    finished: doneCount === steps.length,
    dismissed,
    dismiss,
    loading: me.isPending || routes.isPending || (hasRoute && overview.isPending),
    error: routes.error ?? overview.error ?? null,
    retry: () => { routes.refetch(); overview.refetch() },
    slug: me.data?.workspace_slug ?? '',
    first,
  }
}
