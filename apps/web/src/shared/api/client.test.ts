import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiUrl, server } from '../../test/msw'
import { ApiError, apiFetch, NetworkError, onUnauthenticated, UnauthenticatedError } from './client'

describe('apiFetch', () => {
  afterEach(() => vi.restoreAllMocks())

  it('returns parsed JSON for 2xx', async () => {
    server.use(http.get(apiUrl('/api/things'), () => HttpResponse.json({ id: '1' })))
    await expect(apiFetch('/api/things')).resolves.toEqual({ id: '1' })
  })

  it('returns undefined for 204', async () => {
    server.use(http.post(apiUrl('/api/auth/logout'), () => new HttpResponse(null, { status: 204 })))
    await expect(apiFetch('/api/auth/logout', { method: 'POST' })).resolves.toBeUndefined()
  })

  it('sends JSON bodies and same-origin credentials', async () => {
    let seen: { body: unknown; type: string | null; credentials: RequestCredentials } | undefined
    server.use(
      http.post(apiUrl('/api/things'), async ({ request }) => {
        seen = {
          body: await request.json(),
          type: request.headers.get('Content-Type'),
          credentials: request.credentials,
        }
        return HttpResponse.json({}, { status: 201 })
      }),
    )
    await apiFetch('/api/things', { method: 'POST', json: { name: 'Олена' } })
    expect(seen).toEqual({
      body: { name: 'Олена' },
      type: 'application/json',
      credentials: 'same-origin',
    })
  })

  it('turns 401 into UnauthenticatedError and notifies listeners', async () => {
    server.use(
      http.get(apiUrl('/api/people'), () =>
        HttpResponse.json(
          { error: { code: 'unauthenticated', message: 'Потрібно увійти' } },
          { status: 401 },
        ),
      ),
    )
    const listener = vi.fn()
    const unsubscribe = onUnauthenticated(listener)

    await expect(apiFetch('/api/people')).rejects.toBeInstanceOf(UnauthenticatedError)
    expect(listener).toHaveBeenCalledOnce()

    unsubscribe()
    await expect(apiFetch('/api/people')).rejects.toBeInstanceOf(UnauthenticatedError)
    expect(listener).toHaveBeenCalledOnce()
  })

  it('exposes the API error code and validation fields', async () => {
    server.use(
      http.post(apiUrl('/api/organization'), () =>
        HttpResponse.json(
          {
            error: {
              code: 'validation_failed',
              message: 'Перевірте введені дані',
              fields: [{ field: 'name', code: 'required' }],
            },
          },
          { status: 422 },
        ),
      ),
    )
    const err = await apiFetch('/api/organization', { method: 'POST', json: {} }).catch(
      (e: unknown) => e,
    )
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({
      status: 422,
      code: 'validation_failed',
      fields: [{ field: 'name', code: 'required' }],
    })
  })

  it('keeps the extra properties of an error, such as the id of a duplicate', async () => {
    server.use(
      http.post(apiUrl('/api/things'), () =>
        HttpResponse.json(
          { error: { code: 'item_name_taken', message: 'x', id: 'i1' } },
          { status: 409 },
        ),
      ),
    )
    const err = await apiFetch('/api/things', { method: 'POST', json: {} }).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).details).toMatchObject({ id: 'i1' })
  })

  it('reports a non-JSON server failure as ApiError with status', async () => {
    server.use(
      http.get(apiUrl('/api/things'), () => new HttpResponse('Bad gateway', { status: 502 })),
    )
    await expect(apiFetch('/api/things')).rejects.toMatchObject({ status: 502, code: 'http_502' })
  })

  it('reports network failures as NetworkError', async () => {
    server.use(http.get(apiUrl('/api/things'), () => HttpResponse.error()))
    await expect(apiFetch('/api/things')).rejects.toBeInstanceOf(NetworkError)
  })
})
