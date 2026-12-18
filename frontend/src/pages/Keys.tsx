import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type ApiKey } from '../api/client'
import { gatewayUrl } from '../components/gateway'
import {
  Badge, Button, ConfirmDialog, CopyButton, Empty, ErrorBox, Field, Modal, SecretDialog, Spinner, inputCls,
} from '../components/ui'

function CreateKey({ routeId, onClose, onSecret }: { routeId: string; onClose: () => void; onSecret: (s: string) => void }) {
  const qc = useQueryClient()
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
    <Modal title="New API key" onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-3">
        {create.error && <ErrorBox message={create.error.message} />}
        <Field label="Name" error={err.name}>
          <input className={inputCls} value={name} onChange={(e) => setName(e.target.value)} placeholder="Mobile app" />
        </Field>
        <Field label="Custom rate limit (req/min)" error={err.rpm} hint="Optional. Empty uses the route default.">
          <input inputMode="numeric" className={inputCls} value={rpm} onChange={(e) => setRpm(e.target.value)} />
        </Field>
        <div className="flex justify-end gap-2 pt-2">
          <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" disabled={create.isPending}>{create.isPending ? 'Creating…' : 'Create key'}</Button>
        </div>
      </form>
    </Modal>
  )
}

const fmt = (s?: string | null) => (s ? new Date(s).toLocaleString() : 'Never')

export default function KeysPage() {
  const qc = useQueryClient()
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
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['keys', routeId] })
      setRevoking(null)
    },
  })

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-xl font-semibold text-slate-900">API Keys</h1>
        <Button disabled={!routeId} onClick={() => setCreating(true)}>New key</Button>
      </div>
      {routes.isPending && <Spinner />}
      {routes.error && <ErrorBox message={routes.error.message} onRetry={() => routes.refetch()} />}
      {routes.data?.length === 0 && <Empty title="Create a route first" hint="API keys belong to a route." />}
      {!!routes.data?.length && (
        <>
          <Field label="Route">
            <select className={inputCls} value={routeId} onChange={(e) => setPicked(e.target.value)}>
              {routes.data.map((r) => (
                <option key={r.id} value={r.id}>{r.path_prefix} → {r.target_url}</option>
              ))}
            </select>
          </Field>
          {route && me.data && (
            <div className="mt-3 flex items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded bg-slate-100 px-2 py-1 text-xs">
                {gatewayUrl(me.data.workspace_slug, route.path_prefix)}
              </code>
              <CopyButton text={gatewayUrl(me.data.workspace_slug, route.path_prefix)} />
            </div>
          )}
          <div className="mt-4">
            {keys.isPending && <Spinner />}
            {keys.error && <ErrorBox message={keys.error.message} onRetry={() => keys.refetch()} />}
            {keys.data?.length === 0 && (
              <Empty title="No keys for this route" hint="Create a key to let a client call this route." action={<Button onClick={() => setCreating(true)}>Create a key</Button>} />
            )}
            {!!keys.data?.length && (
              <ul className="space-y-3">
                {keys.data.map((k) => (
                  <li key={k.id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-white p-4 shadow-sm ring-1 ring-slate-200">
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="font-medium text-slate-900">{k.name}</span>
                        {k.is_revoked && <Badge tone="red">Revoked</Badge>}
                      </div>
                      <div className="mt-1 font-mono text-xs text-slate-500">{k.key_prefix}…</div>
                      <div className="mt-1 text-xs text-slate-500">
                        Last used: {fmt(k.last_used_at)} · Limit: {k.rate_limit_rpm ? `${k.rate_limit_rpm}/min` : 'route default'}
                      </div>
                    </div>
                    {!k.is_revoked && (
                      <Button variant="danger" onClick={() => { revoke.reset(); setRevoking(k) }}>Revoke</Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </>
      )}
      {creating && routeId && <CreateKey routeId={routeId} onClose={() => setCreating(false)} onSecret={setSecret} />}
      {revoking && (
        <ConfirmDialog
          title="Revoke key"
          message={`Revoke "${revoking.name}"? Clients using it get 401 immediately. This cannot be undone.`}
          confirmLabel="Revoke"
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
