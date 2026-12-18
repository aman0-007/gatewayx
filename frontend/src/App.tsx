import { useEffect } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { api, ApiError, setUnauthorizedHandler } from './api/client'
import Layout from './components/Layout'
import { ErrorBox, Spinner } from './components/ui'
import Auth from './pages/Auth'
import KeysPage from './pages/Keys'
import Placeholder from './pages/Placeholder'
import RoutesPage from './pages/Routes'

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
})

function Protected() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  if (me.isPending) return <Spinner />
  if (me.error) {
    if ((me.error as ApiError).status === 401) return <Navigate to="/login" replace />
    return (
      <div className="p-6">
        <ErrorBox message={me.error.message} onRetry={() => me.refetch()} />
      </div>
    )
  }
  return <Layout user={me.data} />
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
        <Route index element={<Placeholder title="Overview" note="Traffic, errors and latency arrive in a later step." />} />
        <Route path="routes" element={<RoutesPage />} />
        <Route path="keys" element={<KeysPage />} />
        <Route path="logs" element={<Placeholder title="Live Logs" note="The live request stream arrives in a later step." />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Shell />
      </BrowserRouter>
    </QueryClientProvider>
  )
}
