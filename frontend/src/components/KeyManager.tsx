import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, Plus } from 'lucide-react'
import { api, type ApiKey, type Route } from '../api/client'
import { relTime, useNow } from '../lib/format'
import {
  Badge, Button, Card, ConfirmDialog, EmptyState, ErrorState, Field, Input, Modal, SecretDialog, Skeleton, Table, Td, Th, useToast,
} from './ui'

function CreateKey({ route, onClose, onSecret }: { route: Route; onClose: () => void; onSecret: (s: string) => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [name, setName] = useState('')
  const [rpm, setRpm] = useState('')
  const [err, setErr] = useState<{ name?: string; rpm?: string }>({})
  const create = useMutation({
    mutationFn: async () => {
      // Pass the raw key to the dialog and keep it out of the mutation/query cache.
      const { key, ...created } = await api.createKey(route.id, {
        name: name.trim(),
        ...(rpm.trim() ? { rate_limit_rpm: Number(rpm) } : {}),
      })
      onSecret(key ?? '')
      return created
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['keys', route.id] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      toast('API key created')
      onClose()
    },
  })
  function submit(e: FormEvent) {
    e.preventDefault()
    const er: typeof err = {}
    if (!name.trim() || name.length > 100) er.name = 'Give the key a name, up to 100 characters.'
    if (rpm.trim()) {
      const n = Number(rpm)
      if (!Number.isInteger(n) || n < 1 || n > 1000000) er.rpm = 'Use a whole number from 1 to 1,000,000, or leave it empty.'
    }
    setErr(er)
    if (!Object.keys(er).length) create.mutate()
  }
  return (
    <Modal title="New API key" description={`For ${route.path_prefix}. The full key is shown once, right after you create it.`} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        {create.error && <ErrorState message={create.error.message} compact />}
        <Field label="Name" error={err.name} hint="Who or what uses this key, such as a customer or an app.">
          {(p) => <Input {...p} invalid={p.invalid} data-autofocus value={name} onChange={(e) => setName(e.target.value)} placeholder="Acme mobile app" />}
        </Field>
        <Field label="Custom rate limit (requests per minute)" error={err.rpm} hint={`Optional. Leave empty to use the route's ${route.rate_limit_rpm}/min.`}>
          {(p) => <Input {...p} invalid={p.invalid} inputMode="numeric" className="num" value={rpm} onChange={(e) => setRpm(e.target.value)} />}
        </Field>
        <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:justify-end">
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" loading={create.isPending}>{create.isPending ? 'Creating…' : 'Create key'}</Button>
        </div>
      </form>
    </Modal>
  )
}

const KeyStatus = ({ k }: { k: ApiKey }) => (k.is_revoked ? <Badge tone="danger" dot>Revoked</Badge> : <Badge tone="success" dot>Active</Badge>)

/** Key list, create (one-time raw key dialog) and revoke for one route. */
export function KeyManager({ route }: { route: Route }) {
  const qc = useQueryClient()
  const toast = useToast()
  const now = useNow()
  const keys = useQuery({ queryKey: ['keys', route.id], queryFn: () => api.listKeys(route.id) })
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [secret, setSecret] = useState<string | null>(null)
  const revoke = useMutation({
    mutationFn: (k: ApiKey) => api.revokeKey(k.id),
    onSuccess: (_d, k) => {
      qc.invalidateQueries({ queryKey: ['keys', route.id] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      setRevoking(null)
      toast(`Revoked "${k.name}"`)
    },
  })
  const limit = (k: ApiKey) => (k.rate_limit_rpm ? `${k.rate_limit_rpm}/min` : `${route.rate_limit_rpm}/min (route)`)
  const revokeBtn = (k: ApiKey) =>
    !k.is_revoked && (
      <Button variant="secondary" size="sm" icon={<Ban className="size-3.5" strokeWidth={1.5} aria-hidden />} aria-label={`Revoke ${k.name}`} className="!text-danger" onClick={() => { revoke.reset(); setRevoking(k) }}>
        Revoke
      </Button>
    )
  const newBtn = <Button icon={<Plus className="size-4" strokeWidth={1.5} aria-hidden />} onClick={() => setCreating(true)}>New key</Button>

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted">Clients send a key in the <code className="font-mono text-fg">X-API-Key</code> header. Only its prefix is kept.</p>
        {!!keys.data?.length && newBtn}
      </div>
      {keys.isPending && <div className="space-y-2" role="status" aria-label="Loading keys">{[0, 1].map((i) => <Skeleton key={i} className="h-14" />)}</div>}
      {keys.error && <ErrorState message={keys.error.message} onRetry={() => keys.refetch()} />}
      {keys.data?.length === 0 && <EmptyState title="No keys for this route yet. Create one to let a client call it." action={newBtn} />}
      {!!keys.data?.length && (
        <>
          <Card className="hidden md:block">
            <Table caption={`API keys for ${route.path_prefix}`}>
              <thead><tr><Th>Name</Th><Th>Key</Th><Th>Last used</Th><Th>Limit</Th><Th>Status</Th><Th><span className="sr-only">Actions</span></Th></tr></thead>
              <tbody>
                {keys.data.map((k) => (
                  <tr key={k.id} className={k.is_revoked ? 'text-muted' : ''}>
                    <Td className="font-medium">{k.name}</Td>
                    <Td><code className="rounded-sm border border-border bg-surface-2 px-1.5 py-0.5 font-mono text-xs">{k.key_prefix}…</code></Td>
                    <Td className="text-muted" title={k.last_used_at ? new Date(k.last_used_at).toLocaleString() : undefined}>{relTime(k.last_used_at, now)}</Td>
                    <Td className="num text-muted">{limit(k)}</Td>
                    <Td><KeyStatus k={k} /></Td>
                    <Td className="text-right">{revokeBtn(k)}</Td>
                  </tr>
                ))}
              </tbody>
            </Table>
          </Card>
          <ul className="space-y-3 md:hidden">
            {keys.data.map((k) => (
              <li key={k.id}>
                <Card className="p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className={k.is_revoked ? 'truncate font-medium text-muted' : 'truncate font-medium'}>{k.name}</div>
                      <code className="font-mono text-xs text-muted">{k.key_prefix}…</code>
                    </div>
                    <KeyStatus k={k} />
                  </div>
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-muted">
                    <span>Last used {relTime(k.last_used_at, now)} · <span className="num">{limit(k)}</span></span>
                    {revokeBtn(k)}
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </>
      )}
      {creating && <CreateKey route={route} onClose={() => setCreating(false)} onSecret={setSecret} />}
      {revoking && (
        <ConfirmDialog
          title="Revoke key"
          message={`Revoke "${revoking.name}"? Clients using it get 401 right away. This cannot be undone.`}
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
