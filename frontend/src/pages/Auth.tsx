import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BarChart3, Eye, EyeOff, KeyRound, ShieldCheck, Zap, Waypoints } from 'lucide-react'
import { api, ApiError } from '../api/client'
import { Button, ErrorState, Field, Input, useTheme } from '../components/ui'
import { Moon, Sun } from 'lucide-react'

const slugRe = /^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$/
const emailRe = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

type Errors = Partial<Record<'email' | 'password' | 'slug', string>>

const points = [
  { icon: KeyRound, text: 'Per-route API keys, hashed at rest and shown once' },
  { icon: Zap, text: 'Rate limiting, caching and circuit breakers per route' },
  { icon: BarChart3, text: 'Live traffic, latency percentiles and request logs' },
]

function validate(signup: boolean, v: { slug: string; email: string; password: string }): Errors {
  const errs: Errors = {}
  if (!emailRe.test(v.email.trim())) errs.email = 'Enter a valid email address.'
  if (signup) {
    if (!slugRe.test(v.slug.trim().toLowerCase()) || v.slug.includes('--'))
      errs.slug = '3-32 characters: lowercase letters, digits and hyphens; no leading/trailing hyphen.'
    if (v.password.length < 10 || v.password.length > 128) errs.password = 'Password must be 10-128 characters.'
  } else if (!v.password) errs.password = 'Enter your password.'
  return errs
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
  const [touched, setTouched] = useState(false)
  const errors = touched ? validate(signup, { slug, email, password }) : {}

  const m = useMutation({
    mutationFn: () =>
      signup
        ? api.signup({ email: email.trim(), password, workspace_slug: slug.trim().toLowerCase() })
        : api.login({ email: email.trim(), password }),
    onSuccess: (user) => {
      qc.setQueryData(['me'], user)
      nav('/', { replace: true })
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    setTouched(true)
    if (Object.keys(validate(signup, { slug, email, password })).length === 0) m.mutate()
  }

  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-2">
      <aside className="relative hidden flex-col justify-between overflow-hidden bg-[#0f1020] p-12 text-white lg:flex">
        <div className="pointer-events-none absolute -top-32 -right-32 size-[28rem] rounded-full bg-indigo-500/25 blur-3xl" aria-hidden />
        <div className="relative flex items-center gap-2.5 text-lg font-semibold">
          <span className="grid size-9 place-items-center rounded-lg bg-indigo-500"><Waypoints className="size-5" aria-hidden /></span>
          GateWayX
        </div>
        <div className="relative max-w-md">
          <h2 className="text-3xl leading-tight font-semibold">The multi-tenant gateway for your APIs.</h2>
          <p className="mt-3 text-indigo-100/80">Publish, protect and observe every upstream from one control plane.</p>
          <ul className="mt-8 space-y-4">
            {points.map(({ icon: I, text }) => (
              <li key={text} className="flex items-start gap-3 text-sm text-indigo-50/90">
                <span className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-md bg-white/10"><I className="size-4" aria-hidden /></span>
                {text}
              </li>
            ))}
          </ul>
        </div>
        <p className="relative flex items-center gap-2 text-xs text-indigo-100/60"><ShieldCheck className="size-4" aria-hidden /> Secrets are never stored in plain text.</p>
      </aside>

      <main className="relative flex min-h-dvh items-center justify-center p-4 sm:p-8">
        <button onClick={toggle} aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'} className="absolute top-3 right-3 grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2">
          {dark ? <Sun className="size-4" /> : <Moon className="size-4" />}
        </button>
        <form onSubmit={submit} noValidate className="w-full max-w-sm space-y-5 rounded-xl border border-border bg-surface p-6 shadow-md sm:p-8 lg:border-0 lg:bg-transparent lg:p-0 lg:shadow-none">
          <div className="flex items-center gap-2 font-semibold text-fg lg:hidden">
            <span className="grid size-8 place-items-center rounded-lg bg-accent text-accent-fg"><Waypoints className="size-4" aria-hidden /></span>
            GateWayX
          </div>
          <div>
            <h1 className="text-2xl font-semibold">{signup ? 'Create your workspace' : 'Welcome back'}</h1>
            <p className="mt-1 text-sm text-muted">{signup ? 'Set up a gateway workspace in under a minute.' : 'Log in to manage your routes and keys.'}</p>
          </div>
          {m.error && <ErrorState message={(m.error as ApiError).message} compact />}
          {signup && (
            <Field label="Workspace slug" error={errors.slug} hint="Lowercase, unique, used in your gateway URLs: /your-slug/route. Taken slugs are reported on submit.">
              {(p) => <Input {...p} invalid={p.invalid} mono value={slug} onChange={(e) => setSlug(e.target.value)} autoComplete="organization" placeholder="acme-corp" />}
            </Field>
          )}
          <Field label="Email" error={errors.email}>
            {(p) => <Input {...p} invalid={p.invalid} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" placeholder="you@company.com" />}
          </Field>
          <Field label="Password" error={errors.password} hint={signup ? 'At least 10 characters.' : undefined}>
            {(p) => (
              <div className="relative">
                <Input {...p} invalid={p.invalid} type={show ? 'text' : 'password'} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete={signup ? 'new-password' : 'current-password'} className="pr-11" />
                <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Hide password' : 'Show password'} aria-pressed={show} className="absolute inset-y-0 right-0 grid w-11 place-items-center text-subtle hover:text-fg">
                  {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                </button>
              </div>
            )}
          </Field>
          <Button type="submit" className="w-full" loading={m.isPending}>{m.isPending ? 'Please wait…' : signup ? 'Create account' : 'Log in'}</Button>
          <p className="text-center text-sm text-muted">
            {signup ? 'Already have an account? ' : 'No account yet? '}
            <Link className="font-medium text-accent hover:underline" to={signup ? '/login' : '/signup'}>{signup ? 'Log in' : 'Sign up'}</Link>
          </p>
        </form>
      </main>
    </div>
  )
}
