import type { HealthApi } from '../application/ports'

const TIMEOUT_MS = 5000

// Same-origin request to the API's liveness endpoint (web-pwa-shell spec).
export const fetchHealthApi: HealthApi = {
  async isAlive() {
    try {
      const res = await fetch(new URL('/api/healthz', window.location.origin), {
        cache: 'no-store',
        signal: AbortSignal.timeout(TIMEOUT_MS),
      })
      if (!res.ok) return false
      const body: unknown = await res.json()
      return (body as { status?: unknown } | null)?.status === 'ok'
    } catch {
      return false
    }
  },
}
