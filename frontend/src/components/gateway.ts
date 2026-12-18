const base = (import.meta.env.VITE_GATEWAY_URL || 'http://localhost:18080').replace(/\/+$/, '')

/** Public gateway URL for a route, as clients call it. */
export function gatewayUrl(slug: string, pathPrefix: string) {
  return `${base}/${slug}${pathPrefix}`
}

/**
 * Same-origin path that forwards to the data plane (Vite dev proxy "/gw" -> :18080).
 * In production a reverse proxy must provide the same mapping (see .env.example).
 */
export const testProxyBase = (import.meta.env.VITE_TEST_PROXY_BASE || '/gw').replace(/\/+$/, '')
export const gatewayBase = base
