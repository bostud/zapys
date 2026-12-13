import { http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import { fetchHealthApi } from './fetchHealthApi'

describe('fetchHealthApi.isAlive', () => {
  it('is true when /api/healthz answers 200 {"status":"ok"}', async () => {
    server.use(http.get(apiUrl('/api/healthz'), () => HttpResponse.json({ status: 'ok' })))
    await expect(fetchHealthApi.isAlive()).resolves.toBe(true)
  })

  it('is false on an error status', async () => {
    server.use(http.get(apiUrl('/api/healthz'), () => new HttpResponse(null, { status: 502 })))
    await expect(fetchHealthApi.isAlive()).resolves.toBe(false)
  })

  it('is false on a network failure', async () => {
    server.use(http.get(apiUrl('/api/healthz'), () => HttpResponse.error()))
    await expect(fetchHealthApi.isAlive()).resolves.toBe(false)
  })

  it('bypasses HTTP caches', async () => {
    // Node's fetch drops `cache`, so assert what we pass rather than what MSW sees.
    server.use(http.get(apiUrl('/api/healthz'), () => HttpResponse.json({ status: 'ok' })))
    const spy = vi.spyOn(globalThis, 'fetch')
    await fetchHealthApi.isAlive()
    expect(spy.mock.calls[0]?.[1]).toMatchObject({ cache: 'no-store' })
    spy.mockRestore()
  })
})
