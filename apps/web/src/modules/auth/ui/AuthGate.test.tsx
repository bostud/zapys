import { act, render, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { MemoryRouter, useLocation } from 'react-router'
import { describe, expect, it } from 'vitest'
import { apiFetch } from '../../../shared/api/client'
import { apiUrl, server } from '../../../test/msw'
import { fetchAuthApi } from '../infrastructure/fetchAuthApi'
import { AuthGate } from './AuthGate'
import { useAuth } from './authContext'

const olena = { id: 'u1', name: 'Олена Коваль', email: 'olena@example.com', avatarUrl: '' }

function Content() {
  const { user } = useAuth()
  const location = useLocation()
  return (
    <p>
      вміст для {user.name} на {location.pathname}
      {location.search}
    </p>
  )
}

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthGate api={fetchAuthApi}>
        <Content />
      </AuthGate>
    </MemoryRouter>,
  )
}

const signInLink = () => screen.findByRole('link', { name: 'Увійти через Google' })

describe('AuthGate', () => {
  it('shows the sign-in page without a session, keeping the requested route', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () =>
        HttpResponse.json({ error: { code: 'unauthenticated' } }, { status: 401 }),
      ),
    )
    renderAt('/service/calendar?view=week')

    expect(await signInLink()).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fservice%2Fcalendar%3Fview%3Dweek',
    )
    expect(screen.queryByText(/вміст для/)).not.toBeInTheDocument()
  })

  it('renders the route for a signed-in user', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)))
    renderAt('/service/people')

    expect(await screen.findByText('вміст для Олена Коваль на /service/people')).toBeInTheDocument()
  })

  it('does not ask to sign in while offline', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.error()))
    renderAt('/service/people')

    expect(await screen.findByText("Немає з'єднання")).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Увійти через Google' })).not.toBeInTheDocument()
  })

  it('switches to the sign-in page when the session expires mid-work', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)))
    renderAt('/service/storage?filter=out')
    await screen.findByText(/вміст для/)

    server.use(
      http.get(apiUrl('/api/storage/items'), () => new HttpResponse(null, { status: 401 })),
    )
    await act(() => apiFetch('/api/storage/items').catch(() => undefined))

    expect(await signInLink()).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fservice%2Fstorage%3Ffilter%3Dout',
    )
  })

  it('on /sign-in, returns a signed-in user to returnTo', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)))
    renderAt('/sign-in?returnTo=%2Fservice%2Fsales')

    expect(await screen.findByText('вміст для Олена Коваль на /service/sales')).toBeInTheDocument()
  })

  it('on /sign-in without returnTo, sends a signed-in user to the workspace', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)))
    renderAt('/sign-in')

    expect(await screen.findByText('вміст для Олена Коваль на /service')).toBeInTheDocument()
  })

  it('on /sign-in without returnTo, signs a guest in to the workspace', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () =>
        HttpResponse.json({ error: { code: 'unauthenticated' } }, { status: 401 }),
      ),
    )
    renderAt('/sign-in?error=cancelled')

    expect(await signInLink()).toHaveAttribute('href', '/api/auth/google/start?returnTo=%2Fservice')
    expect(screen.getByRole('alert')).toHaveTextContent('Вхід скасовано')
  })
})

describe('AuthGate when the connection returns', () => {
  it('checks the session again by itself', async () => {
    let calls = 0
    server.use(
      http.get(apiUrl('/api/me'), () =>
        ++calls === 1 ? HttpResponse.error() : HttpResponse.json(olena),
      ),
    )
    renderAt('/service/people')
    await screen.findByText("Немає з'єднання")

    act(() => {
      window.dispatchEvent(new Event('online'))
    })
    expect(await screen.findByText('вміст для Олена Коваль на /service/people')).toBeInTheDocument()
  })
})
