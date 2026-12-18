const base = (import.meta.env.VITE_GATEWAY_URL ?? 'http://localhost:8080').replace(/\/+$/, '')

export function gatewayUrl(slug: string, pathPrefix: string) {
  return `${base}/${slug}${pathPrefix}`
}
