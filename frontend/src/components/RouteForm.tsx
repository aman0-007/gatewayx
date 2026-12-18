import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, type Route, type RouteCreate } from '../api/client'
import { Badge, Button, ErrorState, Field, Input, Modal, useToast } from './ui'

const num = (v: string) => (v.trim() === '' ? NaN : Number(v))

/** Create or edit a route. A new route's one-time upstream secret goes to `onSecret`, never to the query cache. */
export function RouteForm({ route, slug, onClose, onSecret }: { route?: Route; slug: string; onClose: () => void; onSecret?: (s: string) => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [f, setF] = useState({
    path_prefix: route?.path_prefix ?? '/',
    target_url: route?.target_url ?? '',
    rate_limit_rpm: String(route?.rate_limit_rpm ?? 60),
    cache_ttl_sec: String(route?.cache_ttl_sec ?? 0),
    max_concurrent: String(route?.max_concurrent ?? 200),
    timeout_ms: String(route?.timeout_ms ?? 5000),
  })
  const [errs, setErrs] = useState<Record<string, string>>({})
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value })

  const save = useMutation({
    mutationFn: async (body: RouteCreate) => {
      if (route) return api.updateRoute(route.id, body)
      const { upstream_secret, ...created } = await api.createRoute(body)
      if (upstream_secret) onSecret?.(upstream_secret)
      return created
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      toast(route ? 'Route saved' : 'Route created')
      onClose()
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    const er: Record<string, string> = {}
    if (!/^\/[A-Za-z0-9._~/-]*$/.test(f.path_prefix) || f.path_prefix.length > 100)
      er.path_prefix = 'Start with / and use letters, digits, / and . _ ~ - (up to 100 characters).'
    try {
      const u = new URL(f.target_url)
      if (u.protocol !== 'http:' && u.protocol !== 'https:') throw new Error()
    } catch {
      er.target_url = 'Enter a full URL starting with http:// or https://.'
    }
    const range = (k: keyof typeof f, lo: number, hi: number) => {
      const n = num(f[k])
      if (!Number.isInteger(n) || n < lo || n > hi) er[k] = `Use a whole number from ${lo.toLocaleString()} to ${hi.toLocaleString()}.`
    }
    range('rate_limit_rpm', 1, 1000000)
    range('cache_ttl_sec', 0, 86400)
    range('max_concurrent', 1, 10000)
    range('timeout_ms', 1, 30000)
    setErrs(er)
    if (Object.keys(er).length) return
    save.mutate({
      path_prefix: f.path_prefix,
      target_url: f.target_url.trim(),
      rate_limit_rpm: num(f.rate_limit_rpm),
      cache_ttl_sec: num(f.cache_ttl_sec),
      max_concurrent: num(f.max_concurrent),
      timeout_ms: num(f.timeout_ms),
      is_active: route?.is_active ?? true,
    })
  }

  const numField = (k: keyof typeof f, label: string, hint: string) => (
    <Field label={label} error={errs[k]} hint={hint}>
      {(p) => <Input {...p} invalid={p.invalid} inputMode="numeric" className="num" value={f[k]} onChange={set(k)} />}
    </Field>
  )
  return (
    <Modal title={route ? `Edit ${route.path_prefix}` : 'New route'} description="A route forwards one path in your workspace to the backend that serves it." onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        {save.error && <ErrorState message={save.error.message} compact />}
        <Field label="Path prefix" error={errs.path_prefix}
          hint={<>Clients call <span className="font-mono text-fg">/{slug || 'your-slug'}{f.path_prefix || '/'}…</span> and the rest of the path is passed on.</>}>
          {(p) => <Input {...p} invalid={p.invalid} mono data-autofocus value={f.path_prefix} onChange={set('path_prefix')} placeholder="/orders" autoCapitalize="none" spellCheck={false} />}
        </Field>
        <Field label="Target URL" error={errs.target_url} hint="Your backend's base URL. Private and internal addresses are refused.">
          {(p) => <Input {...p} invalid={p.invalid} mono value={f.target_url} onChange={set('target_url')} placeholder="https://api.example.com" autoCapitalize="none" spellCheck={false} />}
        </Field>
        <fieldset className="grid gap-4 border-t border-border pt-4 sm:grid-cols-2">
          <legend className="eyebrow mb-1 text-[11px]">Protection</legend>
          {numField('rate_limit_rpm', 'Rate limit (requests/min)', 'Per key. A key can override it.')}
          {numField('cache_ttl_sec', 'Cache TTL (seconds)', '0 turns caching off.')}
          {numField('max_concurrent', 'Max concurrent', 'In-flight requests before new ones get 503.')}
          {numField('timeout_ms', 'Timeout (ms)', 'How long to wait for your backend.')}
        </fieldset>
        <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:justify-end">
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" loading={save.isPending}>{save.isPending ? 'Saving…' : route ? 'Save changes' : 'Create route'}</Button>
        </div>
      </form>
    </Modal>
  )
}

export function BreakerBadge({ state }: { state?: 'closed' | 'open' | 'half-open' }) {
  const s = state ?? 'closed'
  const tone = s === 'open' ? 'danger' : s === 'half-open' ? 'warning' : 'neutral'
  return <Badge tone={tone} dot><span className="sr-only">Circuit breaker </span>breaker {s}</Badge>
}

export function RouteStatus({ active }: { active: boolean }) {
  return <Badge tone={active ? 'success' : 'warning'} dot>{active ? 'Active' : 'Paused'}</Badge>
}

export function PathChip({ path, className }: { path: string; className?: string }) {
  return <code className={`inline-block rounded-sm border border-border bg-surface-2 px-1.5 py-0.5 font-mono text-xs font-medium text-fg ${className ?? ''}`}>{path}</code>
}
