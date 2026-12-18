import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type Route, type RouteCreate } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import { MoreHorizontal, Pause, Pencil, Play, Plus, Route as RouteIcon, Trash2 } from 'lucide-react'
import {
  Badge, Button, Card, ConfirmDialog, CopyButton, EmptyState, ErrorState, Field, Input, Menu, Modal, PageHeader, SecretDialog, Skeleton, Table, Td, Th, useToast,
} from '../components/ui'

const num = (v: string) => (v.trim() === '' ? NaN : Number(v))

function RouteForm({ route, onClose, onSecret }: { route?: Route; onClose: () => void; onSecret: (s: string) => void }) {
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
      // Hand the one-time secret to the dialog and keep it out of the mutation/query cache.
      const { upstream_secret, ...created } = await api.createRoute(body)
      if (upstream_secret) onSecret(upstream_secret)
      return created
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      toast(route ? 'Route updated' : 'Route created')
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

  const num_ = (k: keyof typeof f, label: string, hint?: string) => (
    <Field label={label} error={errs[k]} hint={hint}>
      {(p) => <Input {...p} invalid={p.invalid} inputMode="numeric" className="num" value={f[k]} onChange={set(k)} />}
    </Field>
  )
  return (
    <Modal title={route ? 'Edit route' : 'New route'} description="Map a path on your gateway to an upstream API." onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        {save.error && <ErrorState message={save.error.message} compact />}
        <Field label="Path prefix" error={errs.path_prefix} hint="Requests to /<workspace>/<prefix>/… are forwarded.">
          {(p) => <Input {...p} invalid={p.invalid} mono data-autofocus value={f.path_prefix} onChange={set('path_prefix')} placeholder="/funds" />}
        </Field>
        <Field label="Target URL" error={errs.target_url} hint="The upstream base URL, including http(s)://.">
          {(p) => <Input {...p} invalid={p.invalid} mono value={f.target_url} onChange={set('target_url')} placeholder="https://api.example.com" />}
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          {num_('rate_limit_rpm', 'Rate limit (req/min)', 'Default for keys on this route.')}
          {num_('cache_ttl_sec', 'Cache TTL (sec)', '0 turns caching off.')}
          {num_('max_concurrent', 'Max concurrent', 'In-flight requests before 503.')}
          {num_('timeout_ms', 'Timeout (ms)', 'Upstream response deadline.')}
        </div>
        <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:justify-end">
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" loading={save.isPending}>{save.isPending ? 'Saving…' : 'Save route'}</Button>
        </div>
      </form>
    </Modal>
  )
}

function BreakerBadge({ state }: { state?: 'closed' | 'open' | 'half-open' }) {
  const tone = state === 'open' ? 'danger' : state === 'half-open' ? 'warning' : 'success'
  return <Badge tone={tone} dot>{state ?? 'closed'}</Badge>
}

const Tag = ({ children }: { children: string }) => (
  <span className="num inline-block rounded-md bg-surface-2 px-1.5 py-0.5 text-xs text-muted">{children}</span>
)

export default function RoutesPage() {
  const qc = useQueryClient()
  const toast = useToast()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const [editing, setEditing] = useState<Route | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Route | null>(null)
  const [secret, setSecret] = useState<string | null>(null)

  const toggle = useMutation({
    mutationFn: (r: Route) => api.updateRoute(r.id, { is_active: !r.is_active }),
    onSuccess: (_d, r) => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      toast(r.is_active ? `Paused ${r.path_prefix}` : `Resumed ${r.path_prefix}`)
    },
    onError: (e) => toast(e.message, 'error'),
  })
  const del = useMutation({
    mutationFn: (r: Route) => api.deleteRoute(r.id),
    onSuccess: (_d, r) => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      setDeleting(null)
      toast(`Deleted ${r.path_prefix}`)
    },
  })
  const slug = me.data?.workspace_slug ?? ''

  const actions = (r: Route) => (
    <Menu
      label={`Actions for ${r.path_prefix}`}
      trigger={<MoreHorizontal className="size-4" aria-hidden />}
      items={[
        { label: 'Edit', icon: <Pencil className="size-4" aria-hidden />, onSelect: () => setEditing(r) },
        { label: r.is_active ? 'Pause' : 'Resume', icon: r.is_active ? <Pause className="size-4" aria-hidden /> : <Play className="size-4" aria-hidden />, onSelect: () => toggle.mutate(r) },
        { label: 'Delete', icon: <Trash2 className="size-4" aria-hidden />, danger: true, onSelect: () => { del.reset(); setDeleting(r) } },
      ]}
    />
  )
  const url = (r: Route) => gatewayUrl(slug, r.path_prefix)
  const status = (r: Route) => <Badge tone={r.is_active ? 'success' : 'warning'} dot>{r.is_active ? 'Active' : 'Paused'}</Badge>
  const tags = (r: Route) => (
    <div className="flex flex-wrap gap-1.5">
      <Tag>{`${r.rate_limit_rpm}/min`}</Tag>
      <Tag>{r.cache_ttl_sec ? `cache ${r.cache_ttl_sec}s` : 'no cache'}</Tag>
    </div>
  )

  return (
    <div>
      <PageHeader title="Routes" subtitle="Map gateway paths to upstream APIs and tune protection per route." actions={<Button icon={<Plus className="size-4" aria-hidden />} onClick={() => setEditing('new')}>New route</Button>} />
      {routes.isPending && <div className="space-y-3" role="status" aria-label="Loading routes">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-16" />)}</div>}
      {routes.error && <ErrorState message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data?.length === 0 && (
        <EmptyState icon={RouteIcon} title="No routes yet" hint="A route maps a path on your gateway to an upstream API." action={<Button icon={<Plus className="size-4" aria-hidden />} onClick={() => setEditing('new')}>Create your first route</Button>} />
      )}
      {!!routes.data?.length && (
        <>
          <Card className="hidden md:block">
            <Table caption="Routes">
              <thead>
                <tr><Th>Path</Th><Th>Target</Th><Th>Status</Th><Th>Breaker</Th><Th>Limits</Th><Th><span className="sr-only">Actions</span></Th></tr>
              </thead>
              <tbody>
                {routes.data.map((r) => (
                  <tr key={r.id} className="hover:bg-surface-2/50">
                    <Td><code className="rounded-md bg-surface-2 px-2 py-1 font-mono text-xs font-medium">{r.path_prefix}</code></Td>
                    <Td>
                      <div className="flex max-w-xs items-center gap-1 lg:max-w-md">
                        <span className="min-w-0 truncate font-mono text-xs text-muted" title={r.target_url}>{r.target_url}</span>
                        <CopyButton text={url(r)} iconOnly label={`Copy gateway URL for ${r.path_prefix}`} />
                      </div>
                    </Td>
                    <Td>{status(r)}</Td>
                    <Td><BreakerBadge state={r.breaker_state} /></Td>
                    <Td>{tags(r)}</Td>
                    <Td className="text-right">{actions(r)}</Td>
                  </tr>
                ))}
              </tbody>
            </Table>
          </Card>

          <ul className="space-y-3 md:hidden">
            {routes.data.map((r) => (
              <li key={r.id}>
                <Card className="p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      <code className="rounded-md bg-surface-2 px-2 py-1 font-mono text-xs font-medium">{r.path_prefix}</code>
                      {status(r)}
                    </div>
                    {actions(r)}
                  </div>
                  <div className="mt-3 flex items-center gap-1">
                    <span className="min-w-0 flex-1 truncate font-mono text-xs text-muted" title={r.target_url}>{r.target_url}</span>
                    <CopyButton text={url(r)} iconOnly label={`Copy gateway URL for ${r.path_prefix}`} />
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    {tags(r)}
                    <BreakerBadge state={r.breaker_state} />
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </>
      )}
      {editing && <RouteForm route={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} onSecret={setSecret} />}
      {deleting && (
        <ConfirmDialog
          title="Delete route"
          message={`Delete ${deleting.path_prefix}? Its API keys stop working immediately. This cannot be undone.`}
          confirmLabel="Delete route"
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
