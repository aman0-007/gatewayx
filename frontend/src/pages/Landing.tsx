import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Menu as MenuIcon, Moon, Sun, X } from 'lucide-react'
import Logo from '../components/Logo'
import { buttonClass, CodeBlock, cx, useTheme } from '../components/ui'
import { gatewayUrl } from '../components/gateway'

const DOCS_URL = import.meta.env.VITE_DOCS_URL || '/docs'
const GITHUB_URL = import.meta.env.VITE_GITHUB_URL || ''

const YEAR = new Date().getFullYear()
const exampleUrl = gatewayUrl('acme', '/orders') + '/1042'

function ThemeButton() {
  const { dark, toggle } = useTheme()
  return (
    <button onClick={toggle} aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'} className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg">
      {dark ? <Sun className="size-4" strokeWidth={1.5} /> : <Moon className="size-4" strokeWidth={1.5} />}
    </button>
  )
}

const navLinks = [
  { href: '#how', label: 'How it works' },
  { href: '#inside', label: 'What’s inside' },
  { href: DOCS_URL, label: 'Docs' },
]

function Nav() {
  const [open, setOpen] = useState(false)
  const btn = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!open) return
    const k = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { setOpen(false); btn.current?.focus() }
    }
    document.addEventListener('keydown', k)
    return () => document.removeEventListener('keydown', k)
  }, [open])
  return (
    <header className="sticky top-0 z-40 border-b border-border bg-surface">
      <div className="mx-auto flex h-16 max-w-6xl items-center gap-6 px-5 sm:px-8">
        <Link to="/" aria-label="GateWayX home"><Logo size={22} /></Link>
        <nav aria-label="Primary" className="hidden md:block">
          <ul className="flex gap-6 text-sm">
            {navLinks.map((l) => <li key={l.label}><a href={l.href} className="text-muted transition-colors duration-150 hover:text-fg">{l.label}</a></li>)}
          </ul>
        </nav>
        <div className="ml-auto flex items-center gap-1 sm:gap-2">
          <ThemeButton />
          <Link to="/login" className={buttonClass('ghost', 'md', 'hidden sm:inline-flex text-fg')}>Log in</Link>
          <Link to="/signup" className={buttonClass('primary', 'md', 'hidden sm:inline-flex')}>Get started</Link>
          <button ref={btn} onClick={() => setOpen(!open)} aria-expanded={open} aria-controls="mobile-nav" aria-label={open ? 'Close menu' : 'Open menu'}
            className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg md:hidden">
            {open ? <X className="size-5" strokeWidth={1.5} /> : <MenuIcon className="size-5" strokeWidth={1.5} />}
          </button>
        </div>
      </div>
      {open && (
        <nav id="mobile-nav" aria-label="Primary" className="anim-fade border-t border-border bg-surface px-5 pt-2 pb-5 md:hidden">
          <ul className="flex flex-col">
            {navLinks.map((l) => (
              <li key={l.label}><a href={l.href} onClick={() => setOpen(false)} className="flex min-h-11 items-center border-b border-border text-fg">{l.label}</a></li>
            ))}
          </ul>
          <div className="mt-4 grid grid-cols-2 gap-2">
            <Link to="/login" className={buttonClass('secondary')}>Log in</Link>
            <Link to="/signup" className={buttonClass('primary')}>Get started</Link>
          </div>
        </nav>
      )}
    </header>
  )
}

/* ---------- Hero preview: drawn with the real tokens and labelled sample data ---------- */

const bars = [14, 18, 16, 22, 25, 21, 28, 34, 31, 38, 42, 40, 45, 41, 47, 52, 49, 44, 50, 56, 53, 48, 43, 39]
const limited = new Set([15, 19])
const logRows = [
  ['GET', '/acme/orders/1042', 200, '41 ms', 'HIT'],
  ['POST', '/acme/orders', 201, '118 ms', ''],
  ['GET', '/acme/orders/77', 429, '2 ms', ''],
  ['GET', '/acme/invoices/9', 401, '1 ms', ''],
] as const

function statusClass(s: number) {
  if (s >= 500) return 'text-danger'
  if (s >= 400) return 'text-warning'
  return 'text-success'
}

function Preview() {
  return (
    <figure className="min-w-0">
      <div className="overflow-hidden rounded-md border border-border bg-surface" aria-hidden>
        <div className="flex items-center gap-3 border-b border-border px-4 py-2.5">
          <span className="rounded-sm border border-border bg-surface-2 px-1.5 font-mono text-xs text-fg">/acme/orders</span>
          <span className="truncate font-mono text-xs text-muted">→ https://orders.internal:8443</span>
          <span className="ml-auto inline-flex shrink-0 items-center gap-1.5 text-xs text-success"><span className="size-1.5 rounded-full bg-current" />active</span>
        </div>
        <dl className="grid grid-cols-2 border-b border-border sm:grid-cols-4">
          {[['Requests', '12,480'], ['Errors', '0.4%'], ['p95', '84 ms'], ['Cache hits', '61%']].map(([k, v], i) => (
            <div key={k} className={cx('px-4 py-3', i % 2 === 1 && 'border-l border-border', i >= 2 && 'border-t border-border sm:border-t-0', i === 2 && 'sm:border-l')}>
              <dt className="font-mono text-[10px] tracking-wider text-muted uppercase">{k}</dt>
              <dd className="num mt-1 text-lg font-medium">{v}</dd>
            </div>
          ))}
        </dl>
        <div className="px-4 pt-4 pb-3">
          <div className="mb-2 flex items-center justify-between font-mono text-[10px] tracking-wider text-muted uppercase">
            <span>Requests / hour</span>
            <span className="flex items-center gap-3 normal-case tracking-normal">
              <span className="flex items-center gap-1"><span className="size-2 bg-accent" />ok</span>
              <span className="flex items-center gap-1"><span className="size-2 bg-fg" />429</span>
            </span>
          </div>
          <svg viewBox="0 0 240 64" className="h-24 w-full" preserveAspectRatio="none">
            {[16, 32, 48].map((y) => <line key={y} x1="0" x2="240" y1={y} y2={y} stroke="var(--chart-grid)" strokeWidth="1" vectorEffect="non-scaling-stroke" />)}
            {bars.map((h, i) => (
              <g key={i}>
                <rect x={i * 10 + 1.5} y={64 - h} width="7" height={h} fill="var(--accent)" />
                {limited.has(i) && <rect x={i * 10 + 1.5} y={64 - h - 6} width="7" height="5" fill="var(--fg)" />}
              </g>
            ))}
          </svg>
        </div>
        <ul className="border-t border-border font-mono text-[11.5px]">
          {logRows.map(([m, p, s, t, c]) => (
            <li key={p + s} className="grid grid-cols-[3rem_1fr_auto_auto] items-center gap-3 border-b border-border px-4 py-2 last:border-b-0">
              <span className="text-muted">{m}</span>
              <span className="truncate">{p}</span>
              <span className={cx('num', statusClass(s))}>{s}</span>
              <span className="num w-14 text-right text-muted">{c ? <span className="text-accent-text">{c}</span> : t}</span>
            </li>
          ))}
        </ul>
      </div>
      <figcaption className="mt-2 font-mono text-[11px] text-muted">The route dashboard, shown with sample data.</figcaption>
    </figure>
  )
}

/* ---------- 01 diagram: hand-drawn feel from slightly uneven strokes ---------- */

function sketch(x: number, y: number, w: number, h: number, j = 1.2) {
  return `M${x + j} ${y} L${x + w - j * 0.5} ${y + j * 0.6} L${x + w} ${y + h - j} L${x + j * 0.4} ${y + h + j * 0.3} Z`
}

function Arrow({ x1, y1, x2, y2, dashed }: { x1: number; y1: number; x2: number; y2: number; dashed?: boolean }) {
  const horizontal = y1 === y2
  const dir = horizontal ? Math.sign(x2 - x1) : Math.sign(y2 - y1)
  const head = horizontal
    ? `M${x2 - 8 * dir} ${y2 - 5} L${x2} ${y2} L${x2 - 8 * dir} ${y2 + 5}`
    : `M${x2 - 5} ${y2 - 8 * dir} L${x2} ${y2} L${x2 + 5} ${y2 - 8 * dir}`
  const mid = horizontal ? `Q${(x1 + x2) / 2} ${y1 - 3} ${x2} ${y2}` : `Q${x1 + 3} ${(y1 + y2) / 2} ${x2} ${y2}`
  return (
    <g fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
      <path d={`M${x1} ${y1} ${mid}`} strokeDasharray={dashed ? '5 5' : undefined} />
      <path d={head} />
    </g>
  )
}

const stages = ['key check', 'rate limit', 'cache', 'breaker']

function DiagramWide() {
  return (
    <svg viewBox="0 0 960 280" className="hidden w-full text-fg md:block" role="img" aria-labelledby="dg-t">
      <title id="dg-t">A request goes from the client to GateWayX, which runs a key check, rate limit, cache and circuit breaker, then reaches your backend. Rejected requests return early.</title>
      <g fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round">
        <path d={sketch(16, 100, 150, 76)} />
        <path d={sketch(248, 34, 452, 196, 1.6)} />
        <path d={sketch(788, 100, 156, 76)} />
      </g>
      <text x="91" y="136" textAnchor="middle" className="fill-current font-sans" fontSize="16" fontWeight="500">Client</text>
      <text x="91" y="158" textAnchor="middle" className="fill-[var(--fg-muted)] font-mono" fontSize="11">X-API-Key: gwx_…</text>
      <text x="270" y="66" className="fill-current font-display" fontSize="20" fontWeight="500">GateWay<tspan className="fill-[var(--accent)]">X</tspan></text>
      {stages.map((s, i) => {
        const x = 270 + i * 106
        return (
          <g key={s}>
            <path d={sketch(x, 104, 88, 64, 0.9)} fill="var(--surface)" stroke="currentColor" strokeWidth="1.25" />
            <text x={x + 10} y="124" className="fill-[var(--fg-muted)] font-mono" fontSize="11">{i + 1}</text>
            <text x={x + 44} y="146" textAnchor="middle" className="fill-current font-mono" fontSize="12.5">{s}</text>
            {i < 3 && <Arrow x1={x + 90} y1={136} x2={x + 104} y2={136} />}
          </g>
        )
      })}
      <text x="866" y="136" textAnchor="middle" className="fill-current font-sans" fontSize="16" fontWeight="500">Your backend</text>
      <text x="866" y="158" textAnchor="middle" className="fill-[var(--fg-muted)] font-mono" fontSize="11">any HTTP API</text>
      <Arrow x1={168} y1={136} x2={244} y2={136} />
      <Arrow x1={704} y1={136} x2={784} y2={136} />
      <g fill="none" stroke="var(--accent)" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
        <path d="M482 172 L481 200 Q300 203 91 200 L91 182" strokeDasharray="5 5" />
        <path d="M86 190 L91 181 L96 190" />
      </g>
      <text x="286" y="220" textAnchor="middle" className="fill-[var(--accent-text)] font-mono" fontSize="11">rejected early: 401 · 403 · 429 · 503</text>
    </svg>
  )
}

function DiagramNarrow() {
  return (
    <svg viewBox="0 0 320 520" className="mx-auto w-full max-w-sm text-fg md:hidden" role="img" aria-labelledby="dn-t">
      <title id="dn-t">A request goes from the client to GateWayX, which runs a key check, rate limit, cache and circuit breaker, then reaches your backend.</title>
      <g fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round">
        <path d={sketch(70, 8, 180, 62)} />
        <path d={sketch(14, 110, 292, 250, 1.6)} />
        <path d={sketch(70, 420, 180, 62)} />
      </g>
      <text x="160" y="36" textAnchor="middle" className="fill-current font-sans" fontSize="16" fontWeight="500">Client</text>
      <text x="160" y="56" textAnchor="middle" className="fill-[var(--fg-muted)] font-mono" fontSize="11">X-API-Key: gwx_…</text>
      <Arrow x1={160} y1={72} x2={160} y2={106} />
      <text x="32" y="142" className="fill-current font-display" fontSize="19" fontWeight="500">GateWay<tspan className="fill-[var(--accent)]">X</tspan></text>
      {stages.map((s, i) => {
        const y = 160 + i * 48
        return (
          <g key={s}>
            <path d={sketch(40, y, 240, 36, 0.8)} fill="var(--surface)" stroke="currentColor" strokeWidth="1.25" />
            <text x="54" y={y + 23} className="fill-[var(--fg-muted)] font-mono" fontSize="11">{i + 1}</text>
            <text x="76" y={y + 23} className="fill-current font-mono" fontSize="12.5">{s}</text>
          </g>
        )
      })}
      <Arrow x1={160} y1={362} x2={160} y2={416} />
      <text x="160" y="448" textAnchor="middle" className="fill-current font-sans" fontSize="16" fontWeight="500">Your backend</text>
      <text x="160" y="468" textAnchor="middle" className="fill-[var(--fg-muted)] font-mono" fontSize="11">any HTTP API</text>
      <text x="160" y="508" textAnchor="middle" className="fill-[var(--accent-text)] font-mono" fontSize="11">rejected early: 401 · 403 · 429 · 503</text>
    </svg>
  )
}

const steps = [
  ['Add a route.', <>Map a path in your workspace, like <code className="font-mono text-[13px]">/acme/orders</code>, to the backend that serves it.</>],
  ['Give each customer a key.', 'Keys belong to one route. You can give a key its own rate limit, and revoke it at any time.'],
  ['Send traffic through the gateway.', 'Clients call the gateway URL with their key. Everything else about the request stays the same.'],
] as const

const capabilities = [
  ['API keys per customer', 'Each key belongs to one route. We store only a SHA-256 hash and a short prefix, so the full key is shown once and never again.'],
  ['Rate limiting', 'Sliding-window limits per route, with an optional limit per key. Over the limit you get a 429 with Retry-After, not a slow timeout.'],
  ['Response caching', 'GET responses that are safe to share are cached for a TTL you choose. Requests carrying Authorization or cookies skip the cache.'],
  ['Bulkhead and circuit breaker', 'A cap on concurrent calls per route, and a breaker that stops calling an upstream that keeps failing, so one slow backend can’t take the rest down.'],
  ['Live logs and charts', 'Every request is logged with status, latency and request ID. Watch the stream as it happens, or chart traffic and latency percentiles.'],
  ['SSRF and abuse protection', 'Upstream addresses are checked on every connection, so private networks stay private. Per-IP burst limits and short bans absorb floods.'],
] as const

const curl = `curl -i ${exampleUrl} \\
  -H "X-API-Key: YOUR_API_KEY"`
const js = `const res = await fetch("${exampleUrl}", {
  headers: { "X-API-Key": process.env.GATEWAYX_KEY },
})
if (res.status === 429) {
  const wait = Number(res.headers.get("Retry-After"))
  // back off for \`wait\` seconds, then retry
}`
const response429 = `HTTP/1.1 429 Too Many Requests
Content-Type: application/json
Retry-After: 12
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 0
X-Request-Id: 01JF6Q2W8R5V3T9N4K7M2H8C1D

{"error":"rate limit exceeded"}`

function Section({ id, label, title, children, className }: { id?: string; label: string; title: string; children: ReactNode; className?: string }) {
  return (
    <section id={id} aria-labelledby={`${id ?? label}-h`} className={cx('scroll-mt-20 border-t border-border py-16 sm:py-24', className)}>
      <p className="eyebrow">{label}</p>
      <h2 id={`${id ?? label}-h`} className="font-display mt-3 max-w-2xl text-3xl leading-tight font-medium sm:text-4xl">{title}</h2>
      {children}
    </section>
  )
}

export default function Landing() {
  useEffect(() => {
    document.title = 'GateWayX: an API gateway with per-customer keys, rate limits and live logs'
  }, [])
  return (
    <div className="min-h-dvh">
      <a href="#top" className="sr-only z-[80] rounded-md bg-surface px-3 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2">Skip to content</a>
      <Nav />
      <main id="top" className="mx-auto max-w-6xl px-5 sm:px-8">
        {/* Hero */}
        <section aria-labelledby="hero-h" className="grid gap-12 pt-14 pb-16 sm:pt-20 lg:grid-cols-12 lg:gap-10 lg:pt-24 lg:pb-24">
          <div className="lg:col-span-6 lg:pt-6">
            <p className="eyebrow">API gateway · self-hosted</p>
            <h1 id="hero-h" className="font-display mt-5 text-[44px] leading-[1.02] font-medium sm:text-6xl lg:text-[68px]">
              Put one door in front of your&nbsp;API.
            </h1>
            <p className="mt-6 max-w-lg text-[17px] leading-relaxed text-muted">
              GateWayX sits in front of any HTTP API and adds per-customer keys, rate limits, caching, failure isolation and live logs. Your backend stays as it is.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <Link to="/signup" className={buttonClass('primary', 'md', 'min-h-11 px-5')}>Get started <ArrowRight className="size-4" strokeWidth={1.5} aria-hidden /></Link>
              <a href={DOCS_URL} className={buttonClass('secondary', 'md', 'min-h-11 px-5')}>Read the docs</a>
            </div>
          </div>
          <div className="lg:col-span-6 lg:mt-24 lg:-mr-4">
            <Preview />
          </div>
        </section>

        <Section id="how" label="01 / How it works" title="Requests pass four checks before they reach your backend.">
          <div className="mt-12"><DiagramWide /><DiagramNarrow /></div>
          <ol className="mt-12 grid gap-8 md:grid-cols-3 md:gap-10">
            {steps.map(([t, d], i) => (
              <li key={t} className="border-t border-fg pt-4">
                <p className="num font-mono text-sm text-accent-text">0{i + 1}</p>
                <h3 className="mt-2 font-medium">{t}</h3>
                <p className="mt-1.5 text-sm leading-relaxed text-muted">{d}</p>
              </li>
            ))}
          </ol>
        </Section>

        <section id="inside" aria-labelledby="inside-h" className="scroll-mt-20 border-t border-border py-16 sm:py-24 lg:grid lg:grid-cols-12 lg:gap-10">
          <div className="lg:col-span-4">
            <div className="lg:sticky lg:top-28">
              <p className="eyebrow">02 / What’s inside</p>
              <h2 id="inside-h" className="font-display mt-3 text-3xl leading-tight font-medium sm:text-4xl">The parts you would otherwise build yourself.</h2>
              <p className="mt-4 max-w-sm text-muted">Each one is set per route from the dashboard. Nothing changes in your service.</p>
            </div>
          </div>
          <dl className="mt-10 grid gap-x-10 sm:grid-cols-2 lg:col-span-8 lg:mt-0">
            {capabilities.map(([t, d]) => (
              <div key={t} className="border-t border-border py-6">
                <dt className="font-display text-xl font-medium">{t}</dt>
                <dd className="mt-2 text-sm leading-relaxed text-muted">{d}</dd>
              </div>
            ))}
          </dl>
        </section>

        <Section id="try" label="03 / Try it" title="A key in a header. That is the whole integration.">
          <div className="mt-10 grid gap-6 lg:grid-cols-2">
            <div>
              <p className="mb-3 text-sm text-muted">Call your route through the gateway with the key you created for it.</p>
              <CodeBlock variants={[{ label: 'curl', code: curl }, { label: 'JavaScript', code: js }]} />
            </div>
            <div>
              <p className="mb-3 text-sm text-muted">Over the limit, the gateway answers right away and tells the client when to come back.</p>
              <CodeBlock variants={[{ label: 'Response', code: response429 }]} title="429 response" />
            </div>
          </div>
        </Section>

        <section aria-labelledby="limits-h" className="border-t border-border py-16 sm:py-24 md:grid md:grid-cols-12 md:gap-10">
          <div className="md:col-span-5">
            <p className="eyebrow">04 / Honest limits</p>
            <h2 id="limits-h" className="font-display mt-3 text-3xl leading-tight font-medium sm:text-4xl">What it does not do yet.</h2>
          </div>
          <ul className="mt-8 space-y-5 text-[15px] leading-relaxed md:col-span-7 md:mt-1">
            <li className="border-l-2 border-border pl-4"><strong className="font-medium">v1 runs as a single instance.</strong> <span className="text-muted">Rate-limit counters are shared through Redis, but there is no clustering or failover of the gateway itself.</span></li>
            <li className="border-l-2 border-border pl-4"><strong className="font-medium">Some protection is per instance.</strong> <span className="text-muted">IP blocklists, bulkheads, circuit breakers and the fallback limiter live in memory, so a second instance would keep its own copy.</span></li>
            <li className="border-l-2 border-border pl-4"><strong className="font-medium">It protects at layer 7.</strong> <span className="text-muted">It stops abusive HTTP clients early. It is not DDoS protection: volumetric attacks need to be handled upstream of it.</span></li>
          </ul>
        </section>

        <section aria-labelledby="cta-h" className="border-t border-fg py-16 sm:py-20">
          <div className="flex flex-col gap-8 md:flex-row md:items-end md:justify-between">
            <div>
              <h2 id="cta-h" className="font-display text-4xl leading-tight font-medium sm:text-5xl">Start with one route.</h2>
              <p className="mt-3 max-w-md text-muted">Create a workspace, point a route at your API and send your first request in a few minutes.</p>
            </div>
            <div className="flex flex-wrap gap-3">
              <Link to="/signup" className={buttonClass('primary', 'md', 'min-h-11 px-5')}>Get started</Link>
              <Link to="/login" className={buttonClass('secondary', 'md', 'min-h-11 px-5')}>Log in</Link>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-border">
        <div className="mx-auto flex max-w-6xl flex-col gap-6 px-5 py-10 sm:flex-row sm:items-center sm:justify-between sm:px-8">
          <Logo size={20} />
          <nav aria-label="Footer">
            <ul className="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm text-muted">
              <li><a href={DOCS_URL} className="inline-flex min-h-10 items-center hover:text-fg">Docs</a></li>
              {GITHUB_URL && <li><a href={GITHUB_URL} rel="noopener noreferrer" className="inline-flex min-h-10 items-center hover:text-fg">GitHub</a></li>}
              <li><Link to="/login" className="inline-flex min-h-10 items-center hover:text-fg">Log in</Link></li>
              <li className="font-mono text-xs">© {YEAR} GateWayX</li>
            </ul>
          </nav>
        </div>
      </footer>
    </div>
  )
}
