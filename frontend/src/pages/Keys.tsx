import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import { KeyManager } from '../components/KeyManager'
import { buttonClass, Card, CopyButton, EmptyState, ErrorState, Field, PageHeader, Select, Skeleton } from '../components/ui'

export default function KeysPage() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const [picked, setPicked] = useState('')
  const route = routes.data?.find((r) => r.id === picked) ?? routes.data?.[0]
  const gwUrl = route && me.data ? gatewayUrl(me.data.workspace_slug, route.path_prefix) : ''

  return (
    <div>
      <PageHeader eyebrow="API keys" title="Keys, per route" subtitle="Each key opens exactly one route. Give every customer or app its own." />
      {routes.isPending && <Skeleton className="h-24" />}
      {routes.error && <ErrorState message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data?.length === 0 && (
        <EmptyState title="Keys belong to a route, so create a route first." action={<Link to="/app/routes" className={buttonClass('primary')}>Create a route</Link>} />
      )}
      {route && (
        <div className="space-y-6">
          <Card className="grid gap-4 p-4 md:grid-cols-[minmax(0,20rem)_minmax(0,1fr)] md:items-end">
            <Field label="Route">
              {(p) => (
                <Select {...p} value={route.id} onChange={(e) => setPicked(e.target.value)} className="font-mono text-[13px]">
                  {routes.data!.map((r) => <option key={r.id} value={r.id}>{r.path_prefix}</option>)}
                </Select>
              )}
            </Field>
            {gwUrl && (
              <div className="min-w-0">
                <p className="mb-1.5 text-sm font-medium">Gateway URL</p>
                <div className="flex items-center gap-2">
                  <code className="flex min-h-10 min-w-0 flex-1 items-center truncate rounded-md border border-border bg-surface-2 px-3 font-mono text-xs" title={gwUrl}>{gwUrl}</code>
                  <CopyButton text={gwUrl} iconOnly label="Copy gateway URL" />
                  <Link to={`/app/routes/${route.id}/overview`} className={buttonClass('ghost', 'sm', 'text-fg')}>Details</Link>
                </div>
              </div>
            )}
          </Card>
          <KeyManager key={route.id} route={route} />
        </div>
      )}
    </div>
  )
}
