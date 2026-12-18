import { lazy, Suspense, useEffect, type ReactNode } from 'react'
import { BrowserRouter, Link, Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { api, ApiError, setUnauthorizedHandler } from './api/client'
import { buttonClass, ErrorState, Skeleton, ToastProvider } from './components/ui'
import Logo from './components/Logo'
import Landing from './pages/Landing'
import Auth from './pages/Auth'

// Dashboard code (and recharts, used only by Overview) is split out so the landing page stays small.
const Layout = lazy(() => import('./components/Layout'))
const Overview = lazy(() => import('./pages/Overview'))
const RoutesPage = lazy(() => import('./pages/Routes'))
const RouteDetail = lazy(() => import('./pages/RouteDetail'))
const KeysPage = lazy(() => import('./pages/Keys'))
const LogsPage = lazy(() => import('./pages/Logs'))
const GettingStarted = lazy(() => import('./pages/GettingStarted'))

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
})

const PageLoading = () => (
  <div className="space-y-3 p-8" role="status" aria-label="Loading">
    <Skeleton className="h-8 w-48" />
    <Skeleton className="h-32 w-full" />
  </div>
)

function Protected() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  if (me.isPending) return <PageLoading />
  if (me.error) {
    if ((me.error as ApiError).status === 401) return <Navigate to="/login" replace />
    return (
      <div className="p-6">
        <ErrorState message={me.error.message} onRetry={() => me.refetch()} />
      </div>
    )
  }
  return (
    <Suspense fallback={<PageLoading />}>
      <Layout user={me.data} />
    </Suspense>
  )
}

/** Public pages render immediately; a visitor who turns out to be logged in is sent to /app. */
function PublicOnly({ children }: { children: ReactNode }) {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me, staleTime: 30_000 })
  if (me.data) return <Navigate to="/app" replace />
  return children
}

function NotFound({ embedded }: { embedded?: boolean }) {
  const Wrap = embedded ? 'div' : 'main'
  return (
    <Wrap className={embedded ? 'flex flex-col' : 'flex min-h-dvh flex-col p-6 sm:p-10'}>
      {!embedded && <Link to="/" aria-label="GateWayX home" className="self-start"><Logo size={22} /></Link>}
      <div className={embedded ? 'max-w-lg py-10' : 'my-auto max-w-lg py-16'}>
        <p className="eyebrow">404 / Not found</p>
        <h1 className="font-display mt-3 text-4xl font-medium sm:text-5xl">Nothing behind this door.</h1>
        <p className="mt-4 text-muted">The page you asked for does not exist or has moved. Check the address, or go back to somewhere familiar.</p>
        <div className="mt-8 flex flex-wrap gap-3">
          <Link to="/app" className={buttonClass('primary')}>Open the dashboard</Link>
          <Link to="/" className={buttonClass('secondary')}>Home page</Link>
        </div>
      </div>
    </Wrap>
  )
}

function Shell() {
  const nav = useNavigate()
  useEffect(() => {
    // A 401 only means "session ended" inside the dashboard; public pages probe /me and stay put.
    setUnauthorizedHandler(() => {
      if (!window.location.pathname.startsWith('/app')) return
      queryClient.clear()
      nav('/login', { replace: true })
    })
  }, [nav])
  return (
    <Suspense fallback={<PageLoading />}>
      <Routes>
        <Route path="/" element={<PublicOnly><Landing /></PublicOnly>} />
        <Route path="/login" element={<PublicOnly><Auth mode="login" /></PublicOnly>} />
        <Route path="/signup" element={<PublicOnly><Auth mode="signup" /></PublicOnly>} />
        <Route path="/app" element={<Protected />}>
          <Route index element={<Overview />} />
          <Route path="getting-started" element={<GettingStarted />} />
          <Route path="routes" element={<RoutesPage />} />
          <Route path="routes/:id" element={<RouteDetail />}>
            <Route index element={<Navigate to="overview" replace />} />
            <Route path=":tab" element={null} />
          </Route>
          <Route path="keys" element={<KeysPage />} />
          <Route path="logs" element={<LogsPage />} />
          <Route path="*" element={<NotFound embedded />} />
        </Route>
        <Route path="*" element={<NotFound />} />
      </Routes>
    </Suspense>
  )
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <BrowserRouter>
          <Shell />
        </BrowserRouter>
      </ToastProvider>
    </QueryClientProvider>
  )
}
