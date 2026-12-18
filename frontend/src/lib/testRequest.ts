export const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as const
export type Method = (typeof METHODS)[number]
export const MAX_BODY_BYTES = 100 * 1024

/**
 * The test panel may only call this route: the path must start with /<slug><prefix> at a segment
 * boundary, with no dot segments, encoded slashes or dots, or other tricks that could change which
 * route (or workspace) the gateway resolves. Returns an error message, or null when the path is fine.
 */
export function checkTestPath(path: string, base: string, prefixEndsWithSlash: boolean): string | null {
  const outside = `The path must start with ${base} (this route only).`
  if (!path.startsWith(base)) return outside
  const rest = path.slice(base.length)
  if (!prefixEndsWithSlash && rest !== '' && rest[0] !== '/' && rest[0] !== '?') return outside
  const pathPart = path.split('?')[0]
  if (/[\s\\#]/.test(path)) return 'Remove spaces, backslashes and # from the path.'
  if (/%2e|%2f|%5c/i.test(pathPart)) return 'Encoded dots and slashes are not allowed in the path.'
  if (pathPart.split('/').some((s) => s === '.' || s === '..')) return 'Dot segments (. and ..) are not allowed.'
  if (pathPart.includes('//')) return 'Remove the double slash from the path.'
  try {
    const u = new URL(path, 'http://test.invalid')
    if (u.origin !== 'http://test.invalid' || !u.pathname.startsWith(base)) return outside
  } catch {
    return 'This is not a valid path.'
  }
  return null
}

const TOKEN = /^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/
const BLOCKED = new Set(['x-api-key', 'cookie', 'host', 'content-length', 'connection', 'transfer-encoding'])

export function validateHeaders(rows: { name: string; value: string }[]): string | null {
  for (const r of rows) {
    const n = r.name.trim()
    if (!n && !r.value) continue
    if (!TOKEN.test(n)) return `"${n || '(empty)'}" is not a valid header name.`
    if (BLOCKED.has(n.toLowerCase())) return n.toLowerCase() === 'x-api-key' ? 'Put the key in the API key field instead.' : `${n} cannot be set here.`
    if (/[\r\n]/.test(r.value)) return `The value of ${n} cannot contain line breaks.`
  }
  return null
}

const q = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`

/** curl command for the request. The key is always shown as YOUR_API_KEY. */
export function buildCurl({ method, url, headers, body }: { method: string; url: string; headers: { name: string; value: string }[]; body: string }) {
  const parts = [`curl -i${method === 'GET' ? '' : ` -X ${method}`} ${q(url)}`, `-H ${q('X-API-Key: YOUR_API_KEY')}`]
  for (const h of headers) parts.push(`-H ${q(`${h.name.trim()}: ${h.value}`)}`)
  if (body.trim()) {
    if (!headers.some((h) => h.name.trim().toLowerCase() === 'content-type')) parts.push(`-H ${q('Content-Type: application/json')}`)
    parts.push(`--data ${q(body)}`)
  }
  return parts.join(' \\\n  ')
}

export function prettyBody(text: string, contentType: string | null, truncated: boolean) {
  if (truncated || !contentType?.includes('json')) return text
  try {
    return JSON.stringify(JSON.parse(text), null, 2)
  } catch {
    return text
  }
}

/** Plain-language explanation for common gateway answers. */
export function hintFor(status: number, headers: [string, string][]): string | null {
  const h = (n: string) => headers.find(([k]) => k.toLowerCase() === n)?.[1]
  switch (status) {
    case 401: return 'The API key is missing, unknown or revoked. Paste a key for this route in the API key field.'
    case 403: return 'The key is valid but belongs to another route. Use a key created for this route.'
    case 404: return 'The gateway has no active route for this path. Check the path, and that the route is not paused. If the gateway passed the request on, your backend may not know this path.'
    case 429: {
      const ra = h('retry-after')
      return `Rate limited: this key or client sent too many requests.${ra ? ` Retry after ${ra} second${ra === '1' ? '' : 's'}.` : ''}`
    }
    case 502: return 'The gateway could not get a valid answer from your backend. Check the target URL and that the backend is up.'
    case 503: return 'The gateway refused the request: the route is at its concurrency limit, the circuit breaker is open after repeated backend failures, or the gateway lost its datastore. The body says which.'
    case 504: return 'Your backend did not answer within the route timeout.'
    default: return null
  }
}
