import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type Route, type RouteCreate } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import {
  Badge, Button, ConfirmDialog, CopyButton, Empty, ErrorBox, Field, Modal, SecretDialog, Spinner, inputCls,
} from '../components/ui'

const num = (v: string) => (v.trim() === '' ? NaN : Number(v))

function RouteForm({ route, onClose, onSecret }: { route?: Route; onClose: () => void; onSecret: (s: string) => void }) {
  const qc = useQueryClient()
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
      // Hand the one-time secret to the dialog and keep it out of the mutation/query cache.
      const { upstream_secret, ...created } = await api.createRoute(body)
      if (upstream_secret) onSecret(upstream_secret)
      return created
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      onClose()
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    const er: Record<string, string> = {}
    if (!/^\/[A-Za-z0-9._~/-]*$/.test(f.path_prefix) || f.path_prefix.length > 100)
      er.path_prefix = 'Start with / and use letters, digits and . _ ~ - (max 100).'
    try {
      const u = new URL(f.target_url)
      if (u.protocol !== 'http:' && u.protocol !== 'https:') throw new Error()
    } catch {
      er.target_url = 'Enter a full http(s) URL.'
    }
    const range = (k: keyof typeof f, lo: number, hi: number) => {
      const n = num(f[k])
      if (!Number.isInteger(n) || n < lo || n > hi) er[k] = `Whole number ${lo}-${hi}.`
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

  return (
    <Modal title={route ? 'Edit route' : 'New route'} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-3">
        {save.error && <ErrorBox message={save.error.message} />}
        <Field label="Path prefix" error={errs.path_prefix}>
          <input className={inputCls} value={f.path_prefix} onChange={set('path_prefix')} placeholder="/funds" />
        </Field>
        <Field label="Target URL" error={errs.target_url}>
          <input className={inputCls} value={f.target_url} onChange={set('target_url')} placeholder="https://api.example.com" />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Rate limit (req/min)" error={errs.rate_limit_rpm}>
            <input inputMode="numeric" className={inputCls} value={f.rate_limit_rpm} onChange={set('rate_limit_rpm')} />
          </Field>
          <Field label="Cache TTL (sec)" error={errs.cache_ttl_sec} hint="0 = off">
            <input inputMode="numeric" className={inputCls} value={f.cache_ttl_sec} onChange={set('cache_ttl_sec')} />
          </Field>
          <Field label="Max concurrent" error={errs.max_concurrent}>
            <input inputMode="numeric" className={inputCls} value={f.max_concurrent} onChange={set('max_concurrent')} />
          </Field>
          <Field label="Timeout (ms)" error={errs.timeout_ms}>
            <input inputMode="numeric" className={inputCls} value={f.timeout_ms} onChange={set('timeout_ms')} />
          </Field>
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" disabled={save.isPending}>{save.isPending ? 'Saving…' : 'Save'}</Button>
        </div>
      </form>
    </Modal>
  )
}

function BreakerBadge({ state }: { state?: 'closed' | 'open' | 'half-open' }) {
  const tone = state === 'open' ? 'red' : state === 'half-open' ? 'amber' : 'green'
  return <Badge tone={tone}>{state ?? 'closed'}</Badge>
}

export default function RoutesPage() {
  const qc = useQueryClient()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const [editing, setEditing] = useState<Route | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Route | null>(null)
  const [secret, setSecret] = useState<string | null>(null)

  const toggle = useMutation({
    mutationFn: (r: Route) => api.updateRoute(r.id, { is_active: !r.is_active }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['routes'] }),
  })
  const del = useMutation({
    mutationFn: (r: Route) => api.deleteRoute(r.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      setDeleting(null)
    },
  })
  const slug = me.data?.workspace_slug ?? ''

  return (
    <div>
      <div className="mb-4 flex items-center justify-between gap-2">
        <h1 className="text-xl font-semibold text-slate-900">Routes</h1>
        <Button onClick={() => setEditing('new')}>New route</Button>
      </div>
      {toggle.error && <div className="mb-3"><ErrorBox message={toggle.error.message} /></div>}
      {routes.isPending && <Spinner />}
      {routes.error && <ErrorBox message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data?.length === 0 && (
        <Empty title="No routes yet" hint="A route maps a path on your gateway to an upstream API." action={<Button onClick={() => setEditing('new')}>Create your first route</Button>} />
      )}
      {!!routes.data?.length && (
        <ul className="space-y-3">
          {routes.data.map((r) => {
            const url = gatewayUrl(slug, r.path_prefix)
            return (
              <li key={r.id} className="rounded-lg bg-white p-4 shadow-sm ring-1 ring-slate-200">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-mono font-medium text-slate-900">{r.path_prefix}</span>
                      <Badge tone={r.is_active ? 'green' : 'amber'}>{r.is_active ? 'Active' : 'Paused'}</Badge>
                    </div>
                    <div className="mt-1 break-all text-sm text-slate-500">→ {r.target_url}</div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button variant="secondary" disabled={toggle.isPending} onClick={() => toggle.mutate(r)}>
                      {r.is_active ? 'Pause' : 'Resume'}
                    </Button>
                    <Button variant="secondary" onClick={() => setEditing(r)}>Edit</Button>
                    <Button variant="danger" onClick={() => { del.reset(); setDeleting(r) }}>Delete</Button>
                  </div>
                </div>
                <dl className="mt-3 grid grid-cols-2 gap-2 text-sm sm:grid-cols-5">
                  <div><dt className="text-xs text-slate-500">Rate limit</dt><dd>{r.rate_limit_rpm}/min</dd></div>
                  <div><dt className="text-xs text-slate-500">Cache TTL</dt><dd>{r.cache_ttl_sec ? `${r.cache_ttl_sec}s` : 'Off'}</dd></div>
                  <div><dt className="text-xs text-slate-500">Max concurrent</dt><dd>{r.max_concurrent}</dd></div>
                  <div><dt className="text-xs text-slate-500">Timeout</dt><dd>{r.timeout_ms} ms</dd></div>
                  <div><dt className="text-xs text-slate-500">Circuit breaker</dt><dd><BreakerBadge state={r.breaker_state} /></dd></div>
                </dl>
                <div className="mt-3 flex items-center gap-2">
                  <code className="min-w-0 flex-1 break-all rounded bg-slate-100 px-2 py-1 text-xs">{url}</code>
                  <CopyButton text={url} />
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {editing && (
        <RouteForm
          route={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
          onSecret={setSecret}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title="Delete route"
          message={`Delete ${deleting.path_prefix}? Its API keys stop working immediately. This cannot be undone.`}
          confirmLabel="Delete"
          busy={del.isPending}
          error={del.error?.message}
          onConfirm={() => del.mutate(deleting)}
          onCancel={() => setDeleting(null)}
        />
      )}
      {secret && (
        <SecretDialog title="Route created" secretLabel="upstream secret (sent to your upstream as X-Gateway-Secret)" secret={secret} onClose={() => setSecret(null)} />
      )}
    </div>
  )
}
