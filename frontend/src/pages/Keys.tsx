import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, KeyRound, Plus, Route as RouteIcon } from 'lucide-react'
import { api, type ApiKey } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import { relTime, useNow } from '../lib/format'
import {
  Badge, Button, Card, ConfirmDialog, CopyButton, EmptyState, ErrorState, Field, Input, Modal, PageHeader, SecretDialog, Select, Skeleton, Table, Td, Th, useToast,
} from '../components/ui'

function CreateKey({ routeId, onClose, onSecret }: { routeId: string; onClose: () => void; onSecret: (s: string) => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [name, setName] = useState('')
  const [rpm, setRpm] = useState('')
  const [err, setErr] = useState<{ name?: string; rpm?: string }>({})
  const create = useMutation({
    mutationFn: async () => {
      // Pass the raw key to the dialog and keep it out of the mutation/query cache.
      const { key, ...created } = await api.createKey(routeId, {
        name: name.trim(),
        ...(rpm.trim() ? { rate_limit_rpm: Number(rpm) } : {}),
      })
      onSecret(key ?? '')
      return created
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['keys', routeId] })
      toast('API key created')
      onClose()
    },
  })
  function submit(e: FormEvent) {
    e.preventDefault()
    const er: typeof err = {}
    if (!name.trim() || name.length > 100) er.name = 'Name is required (max 100 characters).'
    if (rpm.trim()) {
      const n = Number(rpm)
      if (!Number.isInteger(n) || n < 1 || n > 1000000) er.rpm = 'Whole number 1-1000000, or leave empty.'
    }
    setErr(er)
    if (!Object.keys(er).length) create.mutate()
  }
  return (
    <Modal title="New API key" description="The key is shown once after creation." onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        {create.error && <ErrorState message={create.error.message} compact />}
        <Field label="Name" error={err.name} hint="Helps you recognize the key later.">
          {(p) => <Input {...p} data-autofocus value={name} onChange={(e) => setName(e.target.value)} placeholder="Mobile app" />}
        </Field>
        <Field label="Custom rate limit (req/min)" error={err.rpm} hint="Optional. Empty uses the route default.">
          {(p) => <Input {...p} inputMode="numeric" className="num" value={rpm} onChange={(e) => setRpm(e.target.value)} />}
        </Field>
        <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:justify-end">
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" loading={create.isPending}>{create.isPending ? 'Creating…' : 'Create key'}</Button>
        </div>
      </form>
    </Modal>
  )
}

export default function KeysPage() {
  const qc = useQueryClient()
  const toast = useToast()
  const now = useNow()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const routes = useQuery({ queryKey: ['routes'], queryFn: api.listRoutes })
  const [picked, setPicked] = useState('')
  const routeId = picked || routes.data?.[0]?.id || ''
  const route = routes.data?.find((r) => r.id === routeId)
  const keys = useQuery({ queryKey: ['keys', routeId], queryFn: () => api.listKeys(routeId), enabled: !!routeId })
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [secret, setSecret] = useState<string | null>(null)
  const revoke = useMutation({
    mutationFn: (k: ApiKey) => api.revokeKey(k.id),
    onSuccess: (_d, k) => {
      qc.invalidateQueries({ queryKey: ['keys', routeId] })
      setRevoking(null)
      toast(`Revoked "${k.name}"`)
    },
  })
  const gwUrl = route && me.data ? gatewayUrl(me.data.workspace_slug, route.path_prefix) : ''
  const limit = (k: ApiKey) => (k.rate_limit_rpm ? `${k.rate_limit_rpm}/min` : 'route default')
  const revokeBtn = (k: ApiKey) =>
    !k.is_revoked && (
      <Button variant="secondary" size="sm" icon={<Ban className="size-3.5" aria-hidden />} aria-label={`Revoke ${k.name}`} className="!text-danger" onClick={() => { revoke.reset(); setRevoking(k) }}>
        Revoke
      </Button>
    )

  return (
    <div>
      <PageHeader title="API Keys" subtitle="Keys authenticate clients calling a route through the gateway." actions={<Button disabled={!routeId} icon={<Plus className="size-4" aria-hidden />} onClick={() => setCreating(true)}>New key</Button>} />
      {routes.isPending && <Skeleton className="h-20" />}
      {routes.error && <ErrorState message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data?.length === 0 && <EmptyState icon={RouteIcon} title="Create a route first" hint="API keys belong to a route." />}
      {!!routes.data?.length && (
        <div className="space-y-5">
          <Card className="space-y-3 p-4">
            <Field label="Route">
              {(p) => (
                <Select {...p} value={routeId} onChange={(e) => setPicked(e.target.value)} className="font-mono text-[13px]">
                  {routes.data.map((r) => <option key={r.id} value={r.id}>{r.path_prefix} → {r.target_url}</option>)}
                </Select>
              )}
            </Field>
            {gwUrl && (
              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 truncate rounded-md border border-border bg-surface-2 px-2.5 py-2 font-mono text-xs text-muted" title={gwUrl}>{gwUrl}</code>
                <CopyButton text={gwUrl} />
              </div>
            )}
          </Card>

          {keys.isPending && <div className="space-y-3" role="status" aria-label="Loading keys">{[0, 1].map((i) => <Skeleton key={i} className="h-14" />)}</div>}
          {keys.error && <ErrorState message={keys.error.message} onRetry={() => keys.refetch()} />}
          {keys.data?.length === 0 && (
            <EmptyState icon={KeyRound} title="No keys for this route" hint="Create a key to let a client call this route." action={<Button icon={<Plus className="size-4" aria-hidden />} onClick={() => setCreating(true)}>Create a key</Button>} />
          )}
          {!!keys.data?.length && (
            <>
              <Card className="hidden md:block">
                <Table caption="API keys">
                  <thead><Tr0 /></thead>
                  <tbody>
                    {keys.data.map((k) => (
                      <tr key={k.id} className={k.is_revoked ? 'opacity-60' : ''}>
                        <Td className="font-medium">{k.name}</Td>
                        <Td><code className="rounded bg-surface-2 px-1.5 py-0.5 font-mono text-xs">{k.key_prefix}…</code></Td>
                        <Td className="text-muted" title={k.last_used_at ? new Date(k.last_used_at).toLocaleString() : undefined}>{relTime(k.last_used_at, now)}</Td>
                        <Td className="num text-muted">{limit(k)}</Td>
                        <Td>{k.is_revoked ? <Badge tone="danger" dot>Revoked</Badge> : <Badge tone="success" dot>Active</Badge>}</Td>
                        <Td className="text-right">{revokeBtn(k)}</Td>
                      </tr>
                    ))}
                  </tbody>
                </Table>
              </Card>
              <ul className="space-y-3 md:hidden">
                {keys.data.map((k) => (
                  <li key={k.id}>
                    <Card className={`p-4 ${k.is_revoked ? 'opacity-70' : ''}`}>
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="truncate font-medium">{k.name}</div>
                          <code className="font-mono text-xs text-muted">{k.key_prefix}…</code>
                        </div>
                        {k.is_revoked ? <Badge tone="danger" dot>Revoked</Badge> : <Badge tone="success" dot>Active</Badge>}
                      </div>
                      <div className="mt-3 flex items-center justify-between gap-2 text-xs text-subtle">
                        <span>Last used {relTime(k.last_used_at, now)} · <span className="num">{limit(k)}</span></span>
                        {revokeBtn(k)}
                      </div>
                    </Card>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
      {creating && routeId && <CreateKey routeId={routeId} onClose={() => setCreating(false)} onSecret={setSecret} />}
      {revoking && (
        <ConfirmDialog
          title="Revoke key"
          message={`Revoke "${revoking.name}"? Clients using it get 401 immediately. This cannot be undone.`}
          confirmLabel="Revoke key"
          busy={revoke.isPending}
          error={revoke.error?.message}
          onConfirm={() => revoke.mutate(revoking)}
          onCancel={() => setRevoking(null)}
        />
      )}
      {secret && <SecretDialog title="API key created" secretLabel="API key" secret={secret} onClose={() => setSecret(null)} />}
    </div>
  )
}

function Tr0() {
  return (
    <tr><Th>Name</Th><Th>Key</Th><Th>Last used</Th><Th>Limit</Th><Th>Status</Th><Th><span className="sr-only">Actions</span></Th></tr>
  )
}
