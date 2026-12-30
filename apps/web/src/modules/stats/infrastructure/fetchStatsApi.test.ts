import { http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { onUnauthenticated } from '../../../shared/api/client'
import { apiUrl, server } from '../../../test/msw'
import { fetchStatsApi } from './fetchStatsApi'

const answer = (body: object | null, status: number) =>
  server.use(http.get(apiUrl('/api/stats'), () => HttpResponse.json(body, { status })))

describe('fetchStatsApi.portal', () => {
  it('returns the three totals', async () => {
    answer({ users: 3, organizations: 2, records: 5 }, 200)
    await expect(fetchStatsApi.portal()).resolves.toEqual({
      users: 3,
      organizations: 2,
      records: 5,
    })
  })

  it.each([429, 500])('fails on %i', async (status) => {
    answer({ error: { code: 'x', message: '' } }, status)
    await expect(fetchStatsApi.portal()).rejects.toThrow()
  })

  it('fails without the network', async () => {
    server.use(http.get(apiUrl('/api/stats'), () => HttpResponse.error()))
    await expect(fetchStatsApi.portal()).rejects.toThrow()
  })

  // An API without the endpoint answers 401: that says nothing about the session.
  it('never ends the session', async () => {
    const ended = vi.fn()
    const unsubscribe = onUnauthenticated(ended)
    answer({ error: { code: 'unauthenticated', message: '' } }, 401)
    await expect(fetchStatsApi.portal()).rejects.toThrow()
    expect(ended).not.toHaveBeenCalled()
    unsubscribe()
  })
})
