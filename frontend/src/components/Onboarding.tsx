import { Link } from 'react-router-dom'
import { Check, X } from 'lucide-react'
import { useOnboarding, type Step } from '../lib/onboarding'
import { gatewayUrl } from './gateway'
import { Button, buttonClass, Card, CodeBlock, cx } from './ui'

function Progress({ done, total }: { done: number; total: number }) {
  return (
    <div className="flex items-center gap-3">
      <div className="flex gap-1" role="progressbar" aria-valuemin={0} aria-valuemax={total} aria-valuenow={done} aria-label="Setup progress">
        {Array.from({ length: total }, (_, i) => <span key={i} className={cx('h-1 w-8', i < done ? 'bg-accent' : 'bg-border')} />)}
      </div>
      <span className="num font-mono text-xs text-muted">{done} of {total} done</span>
    </div>
  )
}

function StepMarker({ s }: { s: Step }) {
  return s.done
    ? <span className="grid size-6 shrink-0 place-items-center rounded-full bg-primary text-primary-fg"><Check className="size-3.5" strokeWidth={2} aria-hidden /><span className="sr-only">Done:</span></span>
    : <span className="num grid size-6 shrink-0 place-items-center rounded-full border border-border-strong font-mono text-xs text-muted">{s.n}</span>
}

function curlFor(slug: string, prefix: string) {
  return `curl -i ${gatewayUrl(slug, prefix)} \\\n  -H "X-API-Key: YOUR_API_KEY"`
}

/** Full checklist for /app/getting-started. */
export function GettingStartedSteps() {
  const o = useOnboarding()
  if (o.loading) return null
  const next = o.steps.find((s) => !s.done)
  return (
    <div className="space-y-8">
      <Progress done={o.doneCount} total={o.steps.length} />
      <ol className="max-w-2xl border-t border-border">
        {o.steps.map((s) => (
          <li key={s.n} className="flex gap-4 border-b border-border py-5">
            <StepMarker s={s} />
            <div className="min-w-0 flex-1">
              <h2 className={cx('font-medium', s.done && 'text-muted')}>{s.title}</h2>
              <p className="mt-1 text-sm text-muted">{s.text}</p>
              {s.n === 3 && o.first && <CodeBlock className="mt-4" variants={[{ label: 'curl', code: curlFor(o.slug, o.first.path_prefix) }]} title="curl · replace YOUR_API_KEY" />}
            </div>
            <Link to={s.to} className={buttonClass(s === next ? 'primary' : 'secondary', 'sm', 'self-start')}>{s.done ? 'Open' : s.cta}</Link>
          </li>
        ))}
      </ol>
      {o.finished && (
        <p className="max-w-2xl border-l-2 border-success pl-4 text-sm">
          <span className="font-medium">All set.</span> <span className="text-muted">Your gateway is taking traffic. Add more routes, or give each customer their own key.</span>
        </p>
      )}
    </div>
  )
}

/** Compact card at the top of Overview until setup is finished or dismissed. */
export function OnboardingCard() {
  const o = useOnboarding()
  if (o.loading || o.error || o.finished || o.dismissed) return null
  const next = o.steps.find((s) => !s.done)!
  return (
    <Card className="flex flex-col gap-4 p-4 sm:flex-row sm:items-center">
      <div className="min-w-0 flex-1">
        <p className="eyebrow text-[11px]">Getting started · step {next.n} of {o.steps.length}</p>
        <p className="mt-1 font-medium">{next.title}</p>
        <p className="text-sm text-muted">{next.text}</p>
        <div className="mt-3"><Progress done={o.doneCount} total={o.steps.length} /></div>
      </div>
      <div className="flex items-center gap-2">
        <Link to={next.to} className={buttonClass('primary')}>{next.cta}</Link>
        <Link to="/app/getting-started" className={buttonClass('ghost', 'md', 'text-fg')}>All steps</Link>
        <Button variant="ghost" size="icon" aria-label="Dismiss getting started" onClick={o.dismiss}><X className="size-4" strokeWidth={1.5} /></Button>
      </div>
    </Card>
  )
}
