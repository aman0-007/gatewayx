import { useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, type User } from '../api/client'
import { Button } from './ui'

const nav = [
  { to: '/', label: 'Overview', end: true },
  { to: '/routes', label: 'Routes' },
  { to: '/keys', label: 'API Keys' },
  { to: '/logs', label: 'Live Logs' },
]

export default function Layout({ user }: { user: User }) {
  const [open, setOpen] = useState(false)
  const qc = useQueryClient()
  const logout = useMutation({
    mutationFn: api.logout,
    onSettled: () => {
      qc.clear()
      window.location.assign('/login')
    },
  })
  return (
    <div className="min-h-screen bg-slate-50 md:flex">
      <header className="flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3 md:hidden">
        <span className="font-semibold text-slate-900">GateWayX</span>
        <button onClick={() => setOpen(!open)} aria-label="Toggle menu" className="rounded p-1 text-slate-600 ring-1 ring-slate-300">
          <span className="block px-2 text-lg leading-none">{open ? '✕' : '☰'}</span>
        </button>
      </header>
      <aside className={`${open ? 'block' : 'hidden'} border-b border-slate-200 bg-white p-4 md:sticky md:top-0 md:flex md:h-screen md:w-60 md:shrink-0 md:flex-col md:border-b-0 md:border-r`}>
        <div className="hidden text-lg font-semibold text-slate-900 md:block">GateWayX</div>
        <div className="mt-1 truncate text-xs text-slate-500 md:mt-2">
          Workspace: <span className="font-mono text-slate-700">{user.workspace_slug}</span>
        </div>
        <nav className="mt-4 flex flex-col gap-1">
          {nav.map((n) => (
            <NavLink
              key={n.to}
              to={n.to}
              end={n.end}
              onClick={() => setOpen(false)}
              className={({ isActive }) =>
                `rounded-md px-3 py-2 text-sm font-medium ${isActive ? 'bg-indigo-50 text-indigo-700' : 'text-slate-600 hover:bg-slate-100'}`
              }
            >
              {n.label}
            </NavLink>
          ))}
        </nav>
        <div className="mt-4 md:mt-auto">
          <div className="mb-2 truncate text-xs text-slate-500">{user.email}</div>
          <Button variant="secondary" className="w-full" onClick={() => logout.mutate()} disabled={logout.isPending}>
            Log out
          </Button>
        </div>
      </aside>
      <main className="min-w-0 flex-1 p-4 md:p-8">
        <Outlet />
      </main>
    </div>
  )
}
