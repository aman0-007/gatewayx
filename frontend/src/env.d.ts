/// <reference types="vite/client" />

declare const __APP_VERSION__: string

interface ImportMetaEnv {
  readonly VITE_GATEWAY_URL?: string
  readonly VITE_DOCS_URL?: string
  readonly VITE_GITHUB_URL?: string
  readonly VITE_TEST_PROXY_BASE?: string
}
