import { lazy, Suspense, useState } from 'react'
import { Link, NavLink, Navigate, useNavigate, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, Pencil, Trash2 } from 'lucide-react'
import { api } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import { KeyManager } from '../components/KeyManager'
import { BreakerBadge, PathChip, RouteForm } from '../components/RouteForm'
import { RouteLogs } from '../components/RouteLogs'
import { TestPanel } from '../components/TestPanel'
import {
  Button, buttonClass, ConfirmDialog, CopyButton, EmptyState, ErrorState, Skeleton, Switch, TabBar, tabLinkClass,
} from '../components/ui'
import { useRouteActions } from '../lib/routeActions'

const RouteOverview = lazy(() => import('../components/RouteOverview'))

const tabs = [
  { to: 'overview', label: 'Overview' },
  { to: 'keys', label: 'Keys' },
  { to: 'logs', label: 'Logs' },
  { to: 'test', label: 'Test' },
] as const

export default function RouteDetail() {
  const { id, tab } = useParams()
  const nav = useNavigate()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const { toggle, del } = useRouteActions(() => nav('/app/routes', { replace: true }))

  if (tab && !tabs.some((t) => t.to === tab)) return <Navigate to="../overview" replace relative="path" />
  const route = routes.data?.find((r) => r.id === id)
  const slug = me.data?.workspace_slug ?? ''
  const url = route ? gatewayUrl(slug, route.path_prefix) : ''

  return (
    <div>
      <Link to="/app/routes" className="mb-3 inline-flex min-h-10 items-center gap-1.5 text-sm text-muted hover:text-fg">
        <ArrowLeft className="size-4" strokeWidth={1.5} aria-hidden /> All routes
      </Link>
      {routes.isPending && <div className="space-y-3" role="status" aria-label="Loading route"><Skeleton className="h-10 w-64" /><Skeleton className="h-24 w-full" /></div>}
      {routes.error && <ErrorState message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data && !route && (
        <EmptyState title="This route does not exist, or it was deleted." action={<Link className={buttonClass('secondary')} to="/app/routes">Back to routes</Link>} />
      )}
      {route && (
        <>
          <header className="mb-5 border-b border-border pb-5">
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div className="min-w-0">
                <p className="eyebrow mb-2">Route</p>
                <h1 className="flex flex-wrap items-center gap-3">
                  <PathChip path={route.path_prefix} className="!text-base" />
                  <span className="sr-only">route</span>
                </h1>
                <div className="mt-3 flex min-w-0 items-center gap-1">
                  <code className="min-w-0 truncate font-mono text-xs text-muted sm:text-[13px]" title={url}>{url}</code>
                  <CopyButton text={url} iconOnly variant="ghost" label="Copy gateway URL" />
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <label className="inline-flex min-h-10 items-center gap-2.5 rounded-md border border-border px-3 text-sm">
                  <Switch checked={route.is_active} disabled={toggle.isPending} onChange={() => toggle.mutate(route)} label={route.is_active ? 'Pause route' : 'Resume route'} />
                  <span aria-hidden>{route.is_active ? 'Active' : 'Paused'}</span>
                </label>
                <BreakerBadge state={route.breaker_state} />
                <Button variant="secondary" icon={<Pencil className="size-4" strokeWidth={1.5} aria-hidden />} onClick={() => setEditing(true)}>Edit</Button>
                <Button variant="ghost" size="icon" aria-label="Delete route" className="hover:!text-danger" onClick={() => { del.reset(); setDeleting(true) }}>
                  <Trash2 className="size-4" strokeWidth={1.5} />
                </Button>
              </div>
            </div>
            {!route.is_active && <p className="mt-4 text-sm text-warning">Paused: requests to this route get 404 until you resume it.</p>}
          </header>

          <TabBar label="Route sections">
            {tabs.map((t) => (
              <NavLink key={t.to} to={`/app/routes/${route.id}/${t.to}`} className={({ isActive }) => tabLinkClass(isActive)}>{t.label}</NavLink>
            ))}
          </TabBar>

          <div className="mt-6">
            {tab === 'overview' && (
              <Suspense fallback={<Skeleton className="h-64 w-full" />}>
                <RouteOverview route={route} />
              </Suspense>
            )}
            {tab === 'keys' && <KeyManager route={route} />}
            {tab === 'logs' && <RouteLogs key={route.id} route={route} />}
            {tab === 'test' && slug && <TestPanel key={route.id} route={route} slug={slug} />}
          </div>

          {editing && <RouteForm route={route} slug={slug} onClose={() => setEditing(false)} />}
          {deleting && (
            <ConfirmDialog
              title="Delete route"
              message={`Delete ${route.path_prefix}? Its API keys stop working right away. This cannot be undone.`}
              confirmLabel="Delete route"
              busy={del.isPending}
              error={del.error?.message}
              onConfirm={() => del.mutate(route)}
              onCancel={() => setDeleting(false)}
            />
          )}
        </>
      )}
    </div>
  )
}
