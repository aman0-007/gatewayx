import { useEffect, useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Activity, Flag, KeyRound, LayoutDashboard, LogOut, Menu as MenuIcon, Moon, Route as RouteIcon, Sun, X, type LucideIcon } from 'lucide-react'
import { api, type User } from '../api/client'
import Logo from './Logo'
import { Menu, cx, useTheme } from './ui'

type NavItem = { to: string; label: string; icon: LucideIcon; end?: boolean }
const main: NavItem[] = [
  { to: '/app', label: 'Overview', end: true, icon: LayoutDashboard },
  { to: '/app/routes', label: 'Routes', icon: RouteIcon },
  { to: '/app/keys', label: 'API keys', icon: KeyRound },
  { to: '/app/logs', label: 'Live logs', icon: Activity },
]
const help: NavItem[] = [{ to: '/app/getting-started', label: 'Getting started', icon: Flag }]

function NavGroup({ items, onNavigate }: { items: NavItem[]; onNavigate?: () => void }) {
  return (
    <ul className="flex flex-col gap-0.5">
      {items.map(({ to, label, end, icon: I }) => (
        <li key={to}>
          <NavLink
            to={to}
            end={end}
            onClick={onNavigate}
            className={({ isActive }) =>
              cx('relative flex min-h-10 items-center gap-2.5 rounded-md pr-3 pl-4 text-sm transition-colors duration-150',
                isActive
                  ? 'bg-surface-2 font-medium text-fg before:absolute before:inset-y-2 before:left-0 before:w-0.5 before:bg-accent'
                  : 'text-muted hover:bg-surface-2 hover:text-fg')
            }
          >
            <I className="size-4" strokeWidth={1.5} aria-hidden />
            {label}
          </NavLink>
        </li>
      ))}
    </ul>
  )
}

function Sidebar({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav aria-label="Main" className="flex flex-1 flex-col gap-6">
      <div>
        <p className="eyebrow mb-2 px-4 text-[11px]">Console</p>
        <NavGroup items={main} onNavigate={onNavigate} />
      </div>
      <div>
        <p className="eyebrow mb-2 px-4 text-[11px]">Help</p>
        <NavGroup items={help} onNavigate={onNavigate} />
      </div>
    </nav>
  )
}

const Version = () => <p className="px-4 font-mono text-[11px] text-muted">v{__APP_VERSION__}{import.meta.env.DEV ? ' · dev' : ''}</p>

export default function Layout({ user }: { user: User }) {
  const [open, setOpen] = useState(false)
  const qc = useQueryClient()
  const { dark, toggle } = useTheme()
  const { pathname } = useLocation()
  const menuBtn = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLElement>(null)
  const logout = useMutation({
    mutationFn: api.logout,
    onSettled: () => {
      qc.clear()
      window.location.assign('/login')
    },
  })

  // Close the slide-over on navigation.
  const [lastPath, setLastPath] = useState(pathname)
  if (lastPath !== pathname) {
    setLastPath(pathname)
    setOpen(false)
  }

  useEffect(() => {
    if (!open) return
    const btn = menuBtn.current
    panel.current?.querySelector<HTMLElement>('a,button')?.focus()
    const k = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('keydown', k)
    return () => {
      document.removeEventListener('keydown', k)
      btn?.focus()
    }
  }, [open])

  return (
    <div className="min-h-dvh lg:flex">
      <a href="#main" className="sr-only z-[80] rounded-md bg-surface px-3 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2">Skip to content</a>
      <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col gap-8 border-r border-border bg-surface py-5 pr-3 pl-2 lg:flex">
        <Link to="/app" className="self-start px-4" aria-label="GateWayX overview"><Logo size={22} /></Link>
        <Sidebar />
        <Version />
      </aside>

      {open && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="anim-fade absolute inset-0 bg-scrim" onClick={() => setOpen(false)} aria-hidden />
          <aside ref={panel} role="dialog" aria-modal="true" aria-label="Navigation" className="anim-slide absolute inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col gap-6 border-r border-border bg-surface py-4 pr-3 pl-2 shadow-lg">
            <div className="flex items-center justify-between pl-4">
              <Logo size={22} />
              <button onClick={() => setOpen(false)} aria-label="Close menu" className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg"><X className="size-5" strokeWidth={1.5} /></button>
            </div>
            <Sidebar onNavigate={() => setOpen(false)} />
            <Version />
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-border bg-surface px-3 sm:px-6">
          <button ref={menuBtn} onClick={() => setOpen(true)} aria-label="Open menu" aria-expanded={open} className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg lg:hidden">
            <MenuIcon className="size-5" strokeWidth={1.5} />
          </button>
          <Link to="/app" className="lg:hidden" aria-label="GateWayX overview"><Logo variant="mark" size={22} /></Link>
          <p className="ml-1 hidden min-w-0 items-center gap-2 text-sm text-muted sm:flex" title="Workspace">
            <span className="eyebrow text-[11px]">Workspace</span>
            <span className="truncate font-mono text-fg">{user.workspace_slug}</span>
          </p>
          <div className="ml-auto flex items-center gap-1">
            <button onClick={toggle} aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'} className="grid size-10 place-items-center rounded-md text-muted hover:bg-surface-2 hover:text-fg sm:size-9">
              {dark ? <Sun className="size-4" strokeWidth={1.5} /> : <Moon className="size-4" strokeWidth={1.5} />}
            </button>
            <Menu
              label="User menu"
              trigger={<span className="grid size-7 place-items-center rounded-full border border-border-strong font-mono text-xs text-fg uppercase">{user.email.charAt(0)}</span>}
              header={
                <div className="mb-1 border-b border-border px-2.5 py-2">
                  <div className="truncate text-sm font-medium text-fg">{user.email}</div>
                  <div className="truncate font-mono text-xs text-muted">{user.workspace_slug}</div>
                </div>
              }
              items={[{ label: logout.isPending ? 'Logging out…' : 'Log out', icon: <LogOut className="size-4" strokeWidth={1.5} aria-hidden />, onSelect: () => logout.mutate() }]}
            />
          </div>
        </header>
        <main id="main" tabIndex={-1} className="mx-auto w-full min-w-0 max-w-7xl flex-1 p-4 outline-none sm:p-6 lg:p-8">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
