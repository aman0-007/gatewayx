import type { components } from './schema'

export type User = components['schemas']['User']
export type Route = components['schemas']['Route']
export type RouteCreated = components['schemas']['RouteCreated']
export type RouteCreate = components['schemas']['RouteCreate']
export type RouteUpdate = components['schemas']['RouteUpdate']
export type ApiKey = components['schemas']['ApiKey']
export type ApiKeyCreated = components['schemas']['ApiKeyCreated']
export type ApiKeyCreate = components['schemas']['ApiKeyCreate']
export type StatsOverview = components['schemas']['StatsOverview']
export type StatsTraffic = components['schemas']['StatsTraffic']
export type TrafficPoint = components['schemas']['TrafficPoint']
export type RouteLatency = components['schemas']['RouteLatency']
export type StatsLatency = components['schemas']['StatsLatency']
export type TopLimitedIPs = components['schemas']['TopLimitedIPs']
export type LogEvent = components['schemas']['LogEvent']
export type Range = '1h' | '24h' | '7d'
export type SignupRequest = components['schemas']['SignupRequest']
export type LoginRequest = components['schemas']['LoginRequest']

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

let onUnauthorized: () => void = () => {}
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      credentials: 'include',
      headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError(0, 'Cannot reach the server. Is the gateway running?')
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    // Login/signup return 401/409 as ordinary form errors; only other 401s mean the session ended.
    if (res.status === 401 && !path.startsWith('/api/auth/login')) onUnauthorized()
    throw new ApiError(res.status, data?.error ?? `Request failed (${res.status})`)
  }
  return data as T
}

export const api = {
  signup: (b: SignupRequest) => request<User>('POST', '/api/auth/signup', b),
  login: (b: LoginRequest) => request<User>('POST', '/api/auth/login', b),
  logout: () => request<void>('POST', '/api/auth/logout'),
  me: () => request<User>('GET', '/api/auth/me'),
  listRoutes: () => request<Route[]>('GET', '/api/routes'),
  createRoute: (b: RouteCreate) => request<RouteCreated>('POST', '/api/routes', b),
  updateRoute: (id: string, b: RouteUpdate) => request<Route>('PATCH', `/api/routes/${id}`, b),
  deleteRoute: (id: string) => request<void>('DELETE', `/api/routes/${id}`),
  listKeys: (routeId: string) => request<ApiKey[]>('GET', `/api/routes/${routeId}/keys`),
  createKey: (routeId: string, b: ApiKeyCreate) =>
    request<ApiKeyCreated>('POST', `/api/routes/${routeId}/keys`, b),
  overview: (r: Range) => request<StatsOverview>('GET', `/api/stats/overview?range=${r}`),
  traffic: (r: Range, routeId?: string) =>
    request<StatsTraffic>('GET', `/api/stats/traffic?range=${r}${routeId ? `&route_id=${encodeURIComponent(routeId)}` : ''}`),
  latency: (r: Range) => request<StatsLatency>('GET', `/api/stats/latency?range=${r}`),
  topLimitedIps: (r: Range) => request<TopLimitedIPs>('GET', `/api/stats/top-limited-ips?range=${r}`),
  recentLogs: (limit: number) => request<{ logs: LogEvent[] }>('GET', `/api/logs/recent?limit=${limit}`),
  revokeKey: (id: string) => request<ApiKey>('DELETE', `/api/keys/${id}`),
}
