import { readFileSync } from 'node:fs'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf8')) as { version: string }

// Same-origin /api proxy so the session cookie works without CORS.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: { __APP_VERSION__: JSON.stringify(pkg.version) },
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    // /docs is the control plane's Swagger UI, linked from the landing page.
    proxy: {
      '/api': { target: 'http://127.0.0.1:8081' },
      '/docs': { target: 'http://127.0.0.1:8081' },
      // Route test panel: same-origin path to the data plane, so no CORS change is needed.
      // Cookies never cross: the dashboard session must not reach the gateway or an upstream,
      // and an upstream must not set cookies on the dashboard origin.
      '/gw': {
        target: process.env.GW_PROXY_TARGET || 'http://127.0.0.1:18080',
        rewrite: (p) => p.replace(/^\/gw/, '') || '/',
        configure: (proxy) => {
          proxy.on('proxyReq', (req) => req.removeHeader('cookie'))
          proxy.on('proxyRes', (res) => {
            delete res.headers['set-cookie']
          })
        },
      },
    },
  },
})
