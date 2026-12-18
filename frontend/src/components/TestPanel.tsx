import { useMemo, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { Eye, EyeOff, Plus, Send, X } from 'lucide-react'
import type { Route } from '../api/client'
import { statusTone } from '../lib/logs'
import { buildCurl, checkTestPath, hintFor, MAX_BODY_BYTES, METHODS, prettyBody, validateHeaders, type Method } from '../lib/testRequest'
import { gatewayBase, testProxyBase } from './gateway'
import { Badge, Button, Card, CopyButton, ErrorState, Field, Input, Select, cx } from './ui'

type Header = { id: number; name: string; value: string }
type Result = {
  status: number
  statusText: string
  ms: number
  size: number
  headers: [string, string][]
  body: string
  truncated: boolean
}
const HIGHLIGHT = /^(x-cache|x-ratelimit-.*|retry-after|x-request-id)$/i
const BURST = 20
const BURST_CONCURRENCY = 4
let hid = 0

/**
 * Sends a real request through the gateway via the same-origin test proxy.
 * The API key lives only in this component's state: it is sent as X-API-Key, never stored or
 * logged, and is gone when the panel unmounts. Cookies are never sent (credentials: 'omit').
 */
export function TestPanel({ route, slug }: { route: Route; slug: string }) {
  const base = `/${slug}${route.path_prefix}`
  const [method, setMethod] = useState<Method>('GET')
  const [path, setPath] = useState(base)
  const [headers, setHeaders] = useState<Header[]>([])
  const [body, setBody] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [showKey, setShowKey] = useState(false)
  const [errors, setErrors] = useState<{ path?: string; headers?: string; body?: string }>({})
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<Result | null>(null)
  const [netError, setNetError] = useState<string | null>(null)
  const [burst, setBurst] = useState<{ done: number; counts: Record<string, number> } | null>(null)
  const [bursting, setBursting] = useState(false)
  const abort = useRef<AbortController | null>(null)

  const hasBody = method !== 'GET'
  const curl = useMemo(
    () => buildCurl({ method, url: gatewayBase + path, headers: headers.filter((h) => h.name.trim()), body: hasBody ? body : '' }),
    [method, path, headers, body, hasBody],
  )

  /** Validates the form and returns a ready fetch init, or null (and shows errors). */
  function prepare(): { url: string; init: RequestInit } | null {
    const er: typeof errors = {}
    const p = checkTestPath(path, base, route.path_prefix.endsWith('/'))
    if (p) er.path = p
    const h = validateHeaders(headers)
    if (h) er.headers = h
    if (hasBody && body.trim()) {
      try { JSON.parse(body) } catch { er.body = 'The body is not valid JSON.' }
    }
    setErrors(er)
    if (Object.keys(er).length) return null
    const hdrs = new Headers()
    for (const x of headers) if (x.name.trim()) hdrs.set(x.name.trim(), x.value)
    if (apiKey) hdrs.set('X-API-Key', apiKey)
    if (hasBody && body.trim() && !hdrs.has('Content-Type')) hdrs.set('Content-Type', 'application/json')
    return {
      url: testProxyBase + path,
      init: { method, headers: hdrs, body: hasBody && body.trim() ? body : undefined, credentials: 'omit', cache: 'no-store', redirect: 'manual' },
    }
  }

  async function send(e?: FormEvent) {
    e?.preventDefault()
    const req = prepare()
    if (!req) return
    abort.current?.abort()
    const ac = new AbortController()
    abort.current = ac
    const timer = setTimeout(() => ac.abort(), 35_000)
    setBusy(true)
    setNetError(null)
    const t0 = performance.now()
    try {
      const res = await fetch(req.url, { ...req.init, signal: ac.signal })
      const buf = await res.arrayBuffer()
      const ms = Math.round(performance.now() - t0)
      const truncated = buf.byteLength > MAX_BODY_BYTES
      const text = new TextDecoder().decode(truncated ? buf.slice(0, MAX_BODY_BYTES) : buf)
      setResult({
        status: res.type === 'opaqueredirect' ? 0 : res.status,
        statusText: res.type === 'opaqueredirect' ? 'Redirect (not followed)' : res.statusText,
        ms,
        size: buf.byteLength,
        headers: headerList(res.headers),
        body: prettyBody(text, res.headers.get('content-type'), truncated),
        truncated,
      })
    } catch (err) {
      setResult(null)
      setNetError((err as Error).name === 'AbortError'
        ? 'No answer within 35 seconds, so the request was cancelled.'
        : 'Could not reach the test proxy. Is the gateway running, and does the dev server (or your reverse proxy) forward ' + testProxyBase + '?')
    } finally {
      clearTimeout(timer)
      setBusy(false)
    }
  }

  async function sendBurst() {
    const req = prepare()
    if (!req) return
    setBursting(true)
    const counts: Record<string, number> = {}
    let done = 0
    let next = 0
    setBurst({ done: 0, counts: {} })
    const worker = async () => {
      while (next < BURST) {
        next++
        let k = 'network error'
        try {
          const res = await fetch(req.url, req.init)
          await res.arrayBuffer()
          k = String(res.status)
        } catch { /* counted as network error */ }
        counts[k] = (counts[k] ?? 0) + 1
        done++
        setBurst({ done, counts: { ...counts } })
      }
    }
    await Promise.all(Array.from({ length: BURST_CONCURRENCY }, worker))
    setBursting(false)
  }

  const hint = result ? hintFor(result.status, result.headers) : null
  const fieldErr = 'mt-1.5 text-xs text-danger'

  return (
    <div className="grid gap-6 xl:grid-cols-2">
      <form onSubmit={send} noValidate className="min-w-0 space-y-5">
        <div className="grid grid-cols-[7.5rem_minmax(0,1fr)] gap-2">
          <Field label="Method">
            {(p) => (
              <Select {...p} value={method} onChange={(e) => setMethod(e.target.value as Method)} className="font-mono text-[13px]">
                {METHODS.map((m) => <option key={m}>{m}</option>)}
              </Select>
            )}
          </Field>
          <Field label="Path" error={errors.path} hint={<>Must stay under <span className="font-mono text-fg">{base}</span></>}>
            {(p) => <Input {...p} invalid={p.invalid} mono value={path} onChange={(e) => setPath(e.target.value)} autoCapitalize="none" spellCheck={false} />}
          </Field>
        </div>

        <Field label="API key" hint={<>Sent as <span className="font-mono">X-API-Key</span>, kept only on this page and never saved. No key yet? <Link to="../keys" relative="path" className="text-accent-text underline">Create one in the Keys tab</Link>.</>}>
          {(p) => (
            <div className="relative">
              <Input {...p} mono type={showKey ? 'text' : 'password'} value={apiKey} onChange={(e) => setApiKey(e.target.value.trim())} autoComplete="off" spellCheck={false} placeholder="gwx_live_…" className="pr-11" data-1p-ignore data-lpignore="true" />
              <button type="button" onClick={() => setShowKey(!showKey)} aria-label={showKey ? 'Hide API key' : 'Show API key'} aria-pressed={showKey} className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-md text-muted hover:text-fg">
                {showKey ? <EyeOff className="size-4" strokeWidth={1.5} /> : <Eye className="size-4" strokeWidth={1.5} />}
              </button>
            </div>
          )}
        </Field>

        <fieldset>
          <legend className="mb-1.5 text-sm font-medium">Headers <span className="font-normal text-muted">(optional)</span></legend>
          <div className="space-y-2">
            {headers.map((h, i) => (
              <div key={h.id} className="flex gap-2">
                <Input mono aria-label={`Header ${i + 1} name`} placeholder="Accept" value={h.name} onChange={(e) => setHeaders(headers.map((x) => (x.id === h.id ? { ...x, name: e.target.value } : x)))} className="w-2/5" />
                <Input mono aria-label={`Header ${i + 1} value`} placeholder="application/json" value={h.value} onChange={(e) => setHeaders(headers.map((x) => (x.id === h.id ? { ...x, value: e.target.value } : x)))} />
                <Button variant="ghost" size="icon" aria-label={`Remove header ${i + 1}`} onClick={() => setHeaders(headers.filter((x) => x.id !== h.id))}><X className="size-4" strokeWidth={1.5} /></Button>
              </div>
            ))}
            <Button variant="ghost" size="sm" className="text-fg" icon={<Plus className="size-3.5" strokeWidth={1.5} aria-hidden />} onClick={() => setHeaders([...headers, { id: ++hid, name: '', value: '' }])}>Add header</Button>
          </div>
          {errors.headers && <p role="alert" className={fieldErr}>{errors.headers}</p>}
        </fieldset>

        {hasBody && (
          <Field label="JSON body" error={errors.body} hint="Optional. Sent with Content-Type: application/json unless you set another.">
            {(p) => (
              <textarea {...p} aria-invalid={p.invalid || undefined} value={body} onChange={(e) => setBody(e.target.value)} rows={6} spellCheck={false} placeholder={'{\n  "id": 1\n}'}
                className={cx('block w-full rounded-md border bg-surface p-3 font-mono text-[12.5px] text-fg placeholder:text-muted/80 focus:border-fg focus:outline-none focus-visible:outline-2 focus-visible:outline-accent', p.invalid ? 'border-danger' : 'border-border-strong')} />
            )}
          </Field>
        )}

        <div className="flex flex-wrap items-center gap-2">
          <Button type="submit" loading={busy} icon={<Send className="size-4" strokeWidth={1.5} aria-hidden />}>{busy ? 'Sending…' : 'Send request'}</Button>
          <CopyButton text={curl} label="Copy as curl" />
        </div>

        <div className="rounded-md border border-border p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <p className="text-sm font-medium">Send {BURST} requests</p>
              <p className="text-xs text-muted">Uses the real rate limit of this route and key, and counts toward the per-IP burst limit.</p>
            </div>
            <Button variant="secondary" size="sm" loading={bursting} onClick={sendBurst}>{bursting ? `Sending ${burst?.done ?? 0}/${BURST}` : `Send ${BURST}`}</Button>
          </div>
          {burst && (
            <dl className="mt-3 flex flex-wrap gap-2" aria-live="polite">
              {Object.entries(burst.counts).sort().map(([s, n]) => (
                <div key={s} className="flex items-center gap-1.5">
                  <dt><Badge tone={s === 'network error' ? 'danger' : statusTone(Number(s))} mono>{s}</Badge></dt>
                  <dd className="num font-mono text-xs">× {n}</dd>
                </div>
              ))}
              {burst.done === 0 && <dd className="text-xs text-muted">Starting…</dd>}
            </dl>
          )}
        </div>
      </form>

      <section aria-label="Response" aria-live="polite" className="min-w-0">
        {netError && <ErrorState message={netError} onRetry={() => send()} />}
        {!result && !netError && (
          <div className="flex h-full min-h-40 items-center rounded-md border border-dashed border-border-strong/60 p-6 text-sm text-muted">
            The response appears here: status, timing, headers and body.
          </div>
        )}
        {result && (
          <Card className="overflow-hidden">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-border px-4 py-3">
              <Badge tone={result.status ? statusTone(result.status) : 'neutral'} mono className="text-sm">{result.status || '3xx'} {result.statusText}</Badge>
              <span className="num font-mono text-xs text-muted">{result.ms} ms</span>
              <span className="num font-mono text-xs text-muted">{formatBytes(result.size)}</span>
            </div>
            {hint && <p className="border-b border-border bg-surface-2 px-4 py-3 text-sm"><span className="font-medium">What this means: </span>{hint}</p>}
            <details open className="border-b border-border">
              <summary className="flex min-h-10 cursor-pointer items-center px-4 font-mono text-[11px] tracking-wider text-muted uppercase">Headers ({result.headers.length})</summary>
              <dl className="max-h-56 overflow-auto px-4 pb-3 font-mono text-xs">
                {[...result.headers].sort(([a], [b]) => Number(HIGHLIGHT.test(b)) - Number(HIGHLIGHT.test(a)) || a.localeCompare(b)).map(([k, v]) => (
                  <div key={k} className={cx('grid grid-cols-[minmax(0,12rem)_minmax(0,1fr)] gap-3 py-0.5', HIGHLIGHT.test(k) && 'text-fg')}>
                    <dt className={cx('truncate', HIGHLIGHT.test(k) ? 'font-medium text-accent-text' : 'text-muted')}>{k}</dt>
                    <dd className="break-all">{v}</dd>
                  </div>
                ))}
              </dl>
            </details>
            {result.truncated && <p className="border-b border-border px-4 py-2 text-xs text-warning">The body is larger than 100 KB, so only the first 100 KB is shown.</p>}
            <pre tabIndex={0} aria-label="Response body" className="max-h-[28rem] overflow-auto p-4 font-mono text-[12.5px] leading-relaxed break-all whitespace-pre-wrap">{result.body || <span className="text-muted">(empty body)</span>}</pre>
          </Card>
        )}
      </section>
    </div>
  )
}

function headerList(h: Headers) {
  const out: [string, string][] = []
  h.forEach((v, k) => out.push([k, v]))
  return out
}

function formatBytes(n: number) {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}
