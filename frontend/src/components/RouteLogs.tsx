import { useEffect } from 'react'
import { markLogsSeen } from '../lib/onboarding'
import { Link } from 'react-router-dom'
import type { Route } from '../api/client'
import { RECENT_MAX, useLogStream } from '../lib/logs'
import { LogList, ReconnectBanner, StreamControls } from './LogList'
import { buttonClass, EmptyState, ErrorState, Skeleton } from './ui'

/** Logs for one route: the recent window and the live stream, both filtered here in the browser. */
export function RouteLogs({ route }: { route: Route }) {
  const { rows, conn, paused, setPaused, initial, windowFull } = useLogStream(route.path_prefix)
  const any = rows.length > 0
  useEffect(() => {
    if (any) markLogsSeen()
  }, [any])
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="max-w-xl text-xs text-muted">
          Shows this route's requests among your workspace's latest {RECENT_MAX}, then new ones live.
          {windowFull && ' Older requests for this route are not shown.'}
        </p>
        <StreamControls conn={conn} paused={paused} onToggle={() => setPaused(!paused)} />
      </div>
      {conn === 'reconnecting' && <ReconnectBanner />}
      {initial.isPending ? (
        <div className="space-y-2" role="status" aria-label="Loading logs">{Array.from({ length: 5 }, (_, i) => <Skeleton key={i} className="h-10" />)}</div>
      ) : initial.error ? (
        <ErrorState message={initial.error.message} onRetry={() => initial.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="No recent requests for this route. Send one from the Test tab and watch it arrive here." action={<Link to="../test" relative="path" className={buttonClass('secondary')}>Open the Test tab</Link>} />
      ) : (
        <LogList rows={rows} showRequestId />
      )}
    </div>
  )
}
