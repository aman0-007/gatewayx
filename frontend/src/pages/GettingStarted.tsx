import { GettingStartedSteps } from '../components/Onboarding'
import { ErrorState, PageHeader, Skeleton } from '../components/ui'
import { useOnboarding } from '../lib/onboarding'

export default function GettingStarted() {
  const o = useOnboarding()
  return (
    <div>
      <PageHeader eyebrow="Getting started" title={o.finished ? 'You are set up.' : 'From empty workspace to first request'}
        subtitle="Four steps. Each one ticks itself off as soon as the gateway sees it happen." />
      {o.loading && <div className="max-w-2xl space-y-3" role="status" aria-label="Loading progress">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-16" />)}</div>}
      {o.error && <ErrorState message={o.error.message} onRetry={o.retry} />}
      {!o.loading && !o.error && <GettingStartedSteps />}
    </div>
  )
}
