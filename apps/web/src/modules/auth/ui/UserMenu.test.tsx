import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import { fetchAuthApi } from '../infrastructure/fetchAuthApi'
import { AuthProvider, RequireAuth } from './AuthGate'
import { UserMenu } from './UserMenu'

const olena = {
  id: 'u1',
  name: 'Олена Коваль',
  email: 'olena@example.com',
  avatarUrl: 'https://lh3.googleusercontent.com/a/olena',
}

function renderShell() {
  return render(
    <MemoryRouter initialEntries={['/service/people']}>
      <AuthProvider api={fetchAuthApi}>
        <header>
          <UserMenu />
        </header>
        <RequireAuth>
          <p>робочий вміст</p>
        </RequireAuth>
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('UserMenu', () => {
  it('shows the signed-in user name and avatar', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)))
    renderShell()

    expect(await screen.findByText('Олена Коваль')).toBeInTheDocument()
    // Decorative (alt=""): the name is right next to it.
    expect(document.querySelector('img.user-menu__avatar')).toHaveAttribute('src', olena.avatarUrl)
  })

  it('falls back to initials without an avatar', async () => {
    server.use(http.get(apiUrl('/api/me'), () => HttpResponse.json({ ...olena, avatarUrl: '' })))
    renderShell()

    expect(await screen.findByText('ОК')).toBeInTheDocument()
    expect(document.querySelector('img')).not.toBeInTheDocument()
  })

  it('is hidden without a session', async () => {
    server.use(http.get(apiUrl('/api/me'), () => new HttpResponse(null, { status: 401 })))
    renderShell()

    await screen.findByRole('link', { name: 'Увійти через Google' })
    expect(screen.queryByRole('button', { name: 'Вийти' })).not.toBeInTheDocument()
  })

  it('signs out and shows the sign-in page', async () => {
    let loggedOut = false
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.post(apiUrl('/api/auth/logout'), () => {
        loggedOut = true
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderShell()

    await userEvent.click(await screen.findByRole('button', { name: 'Вийти' }))

    expect(await screen.findByRole('link', { name: 'Увійти через Google' })).toBeInTheDocument()
    expect(loggedOut).toBe(true)
    expect(screen.queryByText('робочий вміст')).not.toBeInTheDocument()
  })

  it('stays signed in and says so when sign-out fails offline', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.post(apiUrl('/api/auth/logout'), () => HttpResponse.error()),
    )
    renderShell()

    await userEvent.click(await screen.findByRole('button', { name: 'Вийти' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(/не вдалося вийти/i)
    expect(screen.getByText('робочий вміст')).toBeInTheDocument()
  })
})
