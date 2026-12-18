import { useEffect } from 'react'
import { BrowserRouter, Link, Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { api, ApiError, setUnauthorizedHandler } from './api/client'
import Layout from './components/Layout'
import { Button, ErrorState, Skeleton, ToastProvider } from './components/ui'
import { Compass } from 'lucide-react'
import Auth from './pages/Auth'
import KeysPage from './pages/Keys'
import LogsPage from './pages/Logs'
import Overview from './pages/Overview'
import RoutesPage from './pages/Routes'

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
})

function Protected() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  if (me.isPending)
    return (
      <div className="space-y-3 p-8" role="status" aria-label="Loading">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-32 w-full" />
      </div>
    )
  if (me.error) {
    if ((me.error as ApiError).status === 401) return <Navigate to="/login" replace />
    return (
      <div className="p-6">
        <ErrorState message={me.error.message} onRetry={() => me.refetch()} />
      </div>
    )
  }
  return <Layout user={me.data} />
}

function NotFound() {
  return (
    <main className="grid min-h-dvh place-items-center p-6 text-center">
      <div>
        <div className="mx-auto mb-4 grid size-12 place-items-center rounded-full bg-accent-soft text-accent-soft-fg"><Compass className="size-6" aria-hidden /></div>
        <p className="num text-sm font-medium text-subtle">404</p>
        <h1 className="mt-1 text-2xl font-semibold">Page not found</h1>
        <p className="mt-2 text-sm text-muted">The page you are looking for does not exist or was moved.</p>
        <Link to="/" className="mt-5 inline-block"><Button>Back to overview</Button></Link>
      </div>
    </main>
  )
}

function Shell() {
  const nav = useNavigate()
  useEffect(() => {
    setUnauthorizedHandler(() => {
      queryClient.clear()
      nav('/login', { replace: true })
    })
  }, [nav])
  return (
    <Routes>
      <Route path="/login" element={<Auth mode="login" />} />
      <Route path="/signup" element={<Auth mode="signup" />} />
      <Route element={<Protected />}>
        <Route index element={<Overview />} />
        <Route path="routes" element={<RoutesPage />} />
        <Route path="keys" element={<KeysPage />} />
        <Route path="logs" element={<LogsPage />} />
      </Route>
      <Route path="*" element={<NotFound />} />
    </Routes>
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
