import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Eye, EyeOff, Moon, Sun } from 'lucide-react'
import { api, ApiError } from '../api/client'
import Logo from '../components/Logo'
import { Button, ErrorState, Field, Input, useTheme } from '../components/ui'

const slugRe = /^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$/
const emailRe = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

type Errors = Partial<Record<'email' | 'password' | 'slug', string>>

const facts = [
  ['Keys are hashed.', 'We keep a SHA-256 hash and a short prefix. The full key is shown to you once.'],
  ['Limits live per route.', 'Each route has its own rate limit, cache TTL and concurrency cap.'],
  ['Every request is logged.', 'Status, latency and request ID, streamed live to your dashboard.'],
]

function validate(signup: boolean, v: { slug: string; email: string; password: string }): Errors {
  const errs: Errors = {}
  if (!emailRe.test(v.email.trim())) errs.email = 'Enter a valid email address.'
  if (signup) {
    if (!slugRe.test(v.slug.trim().toLowerCase()) || v.slug.includes('--'))
      errs.slug = 'Use 3 to 32 lowercase letters, digits or single hyphens, starting and ending with a letter or digit.'
    if (v.password.length < 10 || v.password.length > 128) errs.password = 'Use 10 to 128 characters.'
  } else if (!v.password) errs.password = 'Enter your password.'
  return errs
}

function friendly(err: ApiError, signup: boolean) {
  if (err.status === 0) return err.message
  if (!signup && err.status === 401) return 'That email and password do not match. Check both and try again.'
  if (signup && err.status === 409) return `${err.message}. Pick another workspace slug or log in instead.`
  if (err.status === 429) return 'Too many attempts. Wait a minute and try again.'
  return err.message
}

export default function Auth({ mode }: { mode: 'login' | 'signup' }) {
  const signup = mode === 'signup'
  const nav = useNavigate()
  const qc = useQueryClient()
  const { dark, toggle } = useTheme()
  const [slug, setSlug] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [touched, setTouched] = useState<Record<string, boolean>>({})
  const [submitted, setSubmitted] = useState(false)
  const all = validate(signup, { slug, email, password })
  const errors: Errors = Object.fromEntries(Object.entries(all).filter(([k]) => submitted || touched[k]))
  const blur = (k: string) => () => setTouched((t) => ({ ...t, [k]: true }))

  const m = useMutation({
    mutationFn: () =>
      signup
        ? api.signup({ email: email.trim(), password, workspace_slug: slug.trim().toLowerCase() })
        : api.login({ email: email.trim(), password }),
    onSuccess: (user) => {
      qc.setQueryData(['me'], user)
      nav(signup ? '/app/getting-started' : '/app', { replace: true })
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    setSubmitted(true)
    if (Object.keys(all).length === 0) m.mutate()
  }

  const slugPreview = slug.trim().toLowerCase() || 'your-slug'

  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]">
      <aside className="hidden flex-col justify-between border-r border-border bg-surface px-12 py-10 lg:flex">
        <Link to="/" aria-label="GateWayX home" className="self-start"><Logo size={24} /></Link>
        <div className="max-w-md">
          <p className="eyebrow">An API gateway</p>
          <p className="font-display mt-4 text-[40px] leading-[1.08] font-medium">Put one door in front of your API.</p>
          <dl className="mt-10 space-y-5 border-t border-border pt-6">
            {facts.map(([t, d], i) => (
              <div key={t} className="grid grid-cols-[2rem_1fr] gap-x-2">
                <dt className="num font-mono text-xs text-muted pt-0.5">0{i + 1}</dt>
                <dd><span className="font-medium text-fg">{t}</span> <span className="text-muted">{d}</span></dd>
              </div>
            ))}
          </dl>
        </div>
        <p className="font-mono text-xs text-muted">GateWayX v{__APP_VERSION__}</p>
      </aside>

      <main className="relative flex min-h-dvh flex-col p-4 sm:p-8">
        <div className="flex items-center justify-between">
          <Link to="/" aria-label="GateWayX home" className="lg:invisible"><Logo size={22} /></Link>
          <button onClick={toggle} aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'} className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg">
            {dark ? <Sun className="size-4" strokeWidth={1.5} /> : <Moon className="size-4" strokeWidth={1.5} />}
          </button>
        </div>
        <div className="flex flex-1 items-center justify-center py-8">
          <form onSubmit={submit} noValidate className="w-full max-w-sm space-y-5 rounded-md border border-border bg-surface p-6 sm:p-8 lg:border-0 lg:bg-transparent lg:p-0">
            <div>
              <h1 className="font-display text-3xl font-medium">{signup ? 'Create your workspace' : 'Log in'}</h1>
              <p className="mt-2 text-sm text-muted">{signup ? 'One workspace holds your routes, keys and logs.' : 'Welcome back. Your routes are where you left them.'}</p>
            </div>
            {m.error && <ErrorState message={friendly(m.error as ApiError, signup)} compact />}
            {signup && (
              <Field label="Workspace slug" error={errors.slug}
                hint={<>Lowercase letters, digits and hyphens, 3 to 32 characters. It appears in every gateway URL: <span className="font-mono text-fg">/{slugPreview}/…</span></>}>
                {(p) => <Input {...p} invalid={p.invalid} mono value={slug} onChange={(e) => setSlug(e.target.value)} onBlur={blur('slug')} autoComplete="organization" autoCapitalize="none" spellCheck={false} placeholder="acme" />}
              </Field>
            )}
            <Field label="Email" error={errors.email}>
              {(p) => <Input {...p} invalid={p.invalid} type="email" value={email} onChange={(e) => setEmail(e.target.value)} onBlur={blur('email')} autoComplete="email" placeholder="you@company.com" />}
            </Field>
            <Field label="Password" error={errors.password} hint={signup ? 'At least 10 characters. A short sentence works well.' : undefined}>
              {(p) => (
                <div className="relative">
                  <Input {...p} invalid={p.invalid} type={show ? 'text' : 'password'} value={password} onChange={(e) => setPassword(e.target.value)} onBlur={blur('password')} autoComplete={signup ? 'new-password' : 'current-password'} className="pr-11" />
                  <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Hide password' : 'Show password'} aria-pressed={show} className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-md text-muted hover:text-fg">
                    {show ? <EyeOff className="size-4" strokeWidth={1.5} /> : <Eye className="size-4" strokeWidth={1.5} />}
                  </button>
                </div>
              )}
            </Field>
            <Button type="submit" className="w-full" loading={m.isPending}>{m.isPending ? (signup ? 'Creating workspace…' : 'Logging in…') : signup ? 'Create workspace' : 'Log in'}</Button>
            <p className="text-sm text-muted">
              {signup ? 'Already have a workspace? ' : 'New here? '}
              <Link className="font-medium text-accent-text underline-offset-4 hover:underline" to={signup ? '/login' : '/signup'}>{signup ? 'Log in' : 'Create a workspace'}</Link>
            </p>
          </form>
        </div>
      </main>
    </div>
  )
}
