import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../api/client'
import { Button, ErrorBox, Field, inputCls } from '../components/ui'

const slugRe = /^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$/
const emailRe = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

type Errors = Partial<Record<'email' | 'password' | 'slug', string>>

export default function Auth({ mode }: { mode: 'login' | 'signup' }) {
  const signup = mode === 'signup'
  const nav = useNavigate()
  const qc = useQueryClient()
  const [slug, setSlug] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<Errors>({})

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
    const errs: Errors = {}
    if (!emailRe.test(email.trim())) errs.email = 'Enter a valid email address.'
    if (signup) {
      if (!slugRe.test(slug.trim().toLowerCase()) || slug.includes('--'))
        errs.slug = '3-32 characters: lowercase letters, digits and hyphens; no leading/trailing hyphen.'
      if (password.length < 10 || password.length > 128) errs.password = 'Password must be 10-128 characters.'
    } else if (!password) errs.password = 'Enter your password.'
    setErrors(errs)
    if (Object.keys(errs).length === 0) m.mutate()
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
      <form onSubmit={submit} noValidate className="w-full max-w-sm space-y-4 rounded-xl bg-white p-6 shadow">
        <h1 className="text-xl font-semibold text-slate-900">{signup ? 'Create your workspace' : 'Log in to GateWayX'}</h1>
        {m.error && <ErrorBox message={(m.error as ApiError).message} />}
        {signup && (
          <Field label="Workspace slug" error={errors.slug} hint="Used in your gateway URLs.">
            <input className={inputCls} value={slug} onChange={(e) => setSlug(e.target.value)} autoComplete="organization" />
          </Field>
        )}
        <Field label="Email" error={errors.email}>
          <input type="email" className={inputCls} value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" />
        </Field>
        <Field label="Password" error={errors.password} hint={signup ? 'At least 10 characters.' : undefined}>
          <input type="password" className={inputCls} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete={signup ? 'new-password' : 'current-password'} />
        </Field>
        <Button type="submit" className="w-full" disabled={m.isPending}>
          {m.isPending ? 'Please wait…' : signup ? 'Sign up' : 'Log in'}
        </Button>
        <p className="text-center text-sm text-slate-500">
          {signup ? 'Already have an account? ' : 'No account yet? '}
          <Link className="font-medium text-indigo-600 hover:underline" to={signup ? '/login' : '/signup'}>
            {signup ? 'Log in' : 'Sign up'}
          </Link>
        </p>
      </form>
    </div>
  )
}
