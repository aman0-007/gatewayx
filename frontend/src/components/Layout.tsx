import { useEffect, useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Activity, KeyRound, LayoutDashboard, LogOut, Menu as MenuIcon, Moon, Route as RouteIcon, Sun, Waypoints, X } from 'lucide-react'
import { api, type User } from '../api/client'
import { Menu, cx, useTheme } from './ui'

const nav = [
  { to: '/', label: 'Overview', end: true, icon: LayoutDashboard },
  { to: '/routes', label: 'Routes', icon: RouteIcon },
  { to: '/keys', label: 'API Keys', icon: KeyRound },
  { to: '/logs', label: 'Live Logs', icon: Activity },
]

function NavList({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav aria-label="Main" className="flex flex-col gap-0.5">
      {nav.map(({ to, label, end, icon: I }) => (
        <NavLink
          key={to}
          to={to}
          end={end}
          onClick={onNavigate}
          className={({ isActive }) =>
            cx('flex min-h-10 items-center gap-2.5 rounded-md px-3 text-sm font-medium transition-colors duration-150',
              isActive ? 'bg-accent-soft text-accent-soft-fg' : 'text-muted hover:bg-surface-2 hover:text-fg')
          }
        >
          <I className="size-4" aria-hidden />
          {label}
        </NavLink>
      ))}
    </nav>
  )
}

const Brand = () => (
  <div className="flex items-center gap-2 font-semibold text-fg">
    <span className="grid size-7 place-items-center rounded-md bg-accent text-accent-fg"><Waypoints className="size-4" aria-hidden /></span>
    GateWayX
  </div>
)
const Version = () => <p className="px-3 text-xs text-subtle">GateWayX Console · {import.meta.env.MODE === 'production' ? 'build' : 'dev'}</p>

export default function Layout({ user }: { user: User }) {
  const [open, setOpen] = useState(false)
  const qc = useQueryClient()
  const { dark, toggle } = useTheme()
  const logout = useMutation({
    mutationFn: api.logout,
    onSettled: () => {
      qc.clear()
      window.location.assign('/login')
    },
  })
  useEffect(() => {
    if (!open) return
    const k = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('keydown', k)
    return () => document.removeEventListener('keydown', k)
  }, [open])

  return (
    <div className="min-h-dvh lg:flex">
      <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col gap-6 border-r border-border bg-surface p-4 lg:flex">
        <div className="px-1 pt-1"><Brand /></div>
        <NavList />
        <div className="mt-auto"><Version /></div>
      </aside>

      {open && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="anim-fade absolute inset-0 bg-black/55" onClick={() => setOpen(false)} aria-hidden />
          <aside role="dialog" aria-modal="true" aria-label="Navigation" className="anim-slide absolute inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col gap-6 bg-surface p-4 shadow-lg">
            <div className="flex items-center justify-between px-1">
              <Brand />
              <button onClick={() => setOpen(false)} aria-label="Close menu" className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2"><X className="size-5" /></button>
            </div>
            <NavList onNavigate={() => setOpen(false)} />
            <div className="mt-auto"><Version /></div>
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-border bg-surface/90 px-3 backdrop-blur sm:px-6">
          <button onClick={() => setOpen(true)} aria-label="Open menu" aria-expanded={open} className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 lg:hidden"><MenuIcon className="size-5" /></button>
          <div className="lg:hidden"><Brand /></div>
          <div className="ml-auto flex items-center gap-1">
            <span className="hidden max-w-48 truncate rounded-md bg-surface-2 px-2 py-1 text-xs text-muted sm:inline" title="Workspace">
              workspace <span className="font-mono text-fg">{user.workspace_slug}</span>
            </span>
            <button onClick={toggle} aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'} className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg sm:size-9">
              {dark ? <Sun className="size-4" /> : <Moon className="size-4" />}
            </button>
            <Menu
              label="User menu"
              trigger={<span className="grid size-7 place-items-center rounded-full bg-accent-soft text-xs font-semibold text-accent-soft-fg uppercase">{user.email.charAt(0)}</span>}
              header={
                <div className="border-b border-border px-2.5 py-2 mb-1">
                  <div className="truncate text-sm font-medium text-fg">{user.email}</div>
                  <div className="truncate font-mono text-xs text-subtle">{user.workspace_slug}</div>
                </div>
              }
              items={[{ label: logout.isPending ? 'Logging out…' : 'Log out', icon: <LogOut className="size-4" aria-hidden />, onSelect: () => logout.mutate() }]}
            />
          </div>
        </header>
        <main className="mx-auto w-full min-w-0 max-w-7xl flex-1 p-4 sm:p-6 lg:p-8">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
