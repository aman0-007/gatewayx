import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ChevronRight, MoreHorizontal, Pause, Pencil, Play, Plus, Trash2 } from 'lucide-react'
import { api, type Route } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import { BreakerBadge, PathChip, RouteForm, RouteStatus } from '../components/RouteForm'
import {
  Button, Card, ConfirmDialog, CopyButton, EmptyState, ErrorState, Menu, PageHeader, SecretDialog, Skeleton, Table, Td, Th,
} from '../components/ui'
import { useRouteActions } from '../lib/routeActions'

const Tag = ({ children }: { children: string }) => (
  <span className="num inline-block rounded-sm border border-border px-1.5 py-px font-mono text-[11px] text-muted">{children}</span>
)

export default function RoutesPage() {
  const nav = useNavigate()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const [editing, setEditing] = useState<Route | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Route | null>(null)
  const [secret, setSecret] = useState<string | null>(null)
  const { toggle, del } = useRouteActions(() => setDeleting(null))
  const slug = me.data?.workspace_slug ?? ''

  const actions = (r: Route) => (
    <Menu
      label={`Actions for ${r.path_prefix}`}
      trigger={<MoreHorizontal className="size-4" strokeWidth={1.5} aria-hidden />}
      items={[
        { label: 'Open', icon: <ChevronRight className="size-4" strokeWidth={1.5} aria-hidden />, onSelect: () => nav(`/app/routes/${r.id}/overview`) },
        { label: 'Edit', icon: <Pencil className="size-4" strokeWidth={1.5} aria-hidden />, onSelect: () => setEditing(r) },
        { label: r.is_active ? 'Pause' : 'Resume', icon: r.is_active ? <Pause className="size-4" strokeWidth={1.5} aria-hidden /> : <Play className="size-4" strokeWidth={1.5} aria-hidden />, onSelect: () => toggle.mutate(r) },
        { label: 'Delete', icon: <Trash2 className="size-4" strokeWidth={1.5} aria-hidden />, danger: true, onSelect: () => { del.reset(); setDeleting(r) } },
      ]}
    />
  )
  const url = (r: Route) => gatewayUrl(slug, r.path_prefix)
  const tags = (r: Route) => (
    <div className="flex flex-wrap gap-1.5">
      <Tag>{`${r.rate_limit_rpm}/min`}</Tag>
      <Tag>{r.cache_ttl_sec ? `cache ${r.cache_ttl_sec}s` : 'no cache'}</Tag>
    </div>
  )
  const target = (r: Route) => (
    <div className="flex min-w-0 items-center gap-1">
      <span className="min-w-0 truncate font-mono text-xs text-muted" title={r.target_url}>{r.target_url}</span>
      <CopyButton text={r.target_url} iconOnly variant="ghost" label={`Copy target URL of ${r.path_prefix}`} />
    </div>
  )
  const newBtn = <Button icon={<Plus className="size-4" strokeWidth={1.5} aria-hidden />} onClick={() => setEditing('new')}>New route</Button>

  return (
    <div>
      <PageHeader eyebrow="Routes" title="Where requests go" subtitle="Each route maps a path in your workspace to a backend, with its own limits." actions={!!routes.data?.length && newBtn} />
      {routes.isPending && <div className="space-y-2" role="status" aria-label="Loading routes">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-14" />)}</div>}
      {routes.error && <ErrorState message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data?.length === 0 && (
        <EmptyState title="No routes yet. A route is the first thing the gateway needs." action={<Button icon={<Plus className="size-4" strokeWidth={1.5} aria-hidden />} onClick={() => setEditing('new')}>Create your first route</Button>} />
      )}
      {!!routes.data?.length && (
        <>
          <Card className="hidden md:block">
            <Table caption="Routes">
              <thead>
                <tr><Th>Path</Th><Th>Target</Th><Th>Status</Th><Th>Limits</Th><Th><span className="sr-only">Actions</span></Th></tr>
              </thead>
              <tbody>
                {routes.data.map((r) => (
                  <tr key={r.id} className="transition-colors duration-150 hover:bg-surface-2/60">
                    <Td>
                      <Link to={`/app/routes/${r.id}/overview`} className="inline-flex min-h-8 items-center rounded-sm hover:underline" aria-label={`Open route ${r.path_prefix}`}>
                        <PathChip path={r.path_prefix} />
                      </Link>
                    </Td>
                    <Td className="max-w-xs lg:max-w-sm">{target(r)}</Td>
                    <Td><div className="flex flex-wrap gap-1.5"><RouteStatus active={r.is_active} /><BreakerBadge state={r.breaker_state} /></div></Td>
                    <Td>{tags(r)}</Td>
                    <Td className="text-right">
                      <div className="flex items-center justify-end gap-1">
                        <CopyButton text={url(r)} iconOnly variant="ghost" label={`Copy gateway URL for ${r.path_prefix}`} />
                        {actions(r)}
                      </div>
                    </Td>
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
                    <Link to={`/app/routes/${r.id}/overview`} className="flex min-h-10 min-w-0 items-center gap-2" aria-label={`Open route ${r.path_prefix}`}>
                      <PathChip path={r.path_prefix} className="max-w-full truncate" />
                      <ChevronRight className="size-4 shrink-0 text-muted" strokeWidth={1.5} aria-hidden />
                    </Link>
                    {actions(r)}
                  </div>
                  <div className="mt-2">{target(r)}</div>
                  <div className="mt-3 flex flex-wrap items-center gap-1.5">
                    <RouteStatus active={r.is_active} />
                    <BreakerBadge state={r.breaker_state} />
                    {tags(r)}
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </>
      )}
      {editing && <RouteForm route={editing === 'new' ? undefined : editing} slug={slug} onClose={() => setEditing(null)} onSecret={setSecret} />}
      {deleting && (
        <ConfirmDialog
          title="Delete route"
          message={`Delete ${deleting.path_prefix}? Its API keys stop working right away. This cannot be undone.`}
          confirmLabel="Delete route"
          busy={del.isPending}
          error={del.error?.message}
          onConfirm={() => del.mutate(deleting)}
          onCancel={() => setDeleting(null)}
        />
      )}
      {secret && (
        <SecretDialog title="Route created" secretLabel="upstream secret (sent to your backend as X-Gateway-Secret)" secret={secret} onClose={() => setSecret(null)} />
      )}
    </div>
  )
}
