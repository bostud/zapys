import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, useLocation } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import type { AuthApi } from '../../modules/auth/application/ports'
import { NetworkError } from '../../shared/api/client'
import type { OrganizationApi } from '../../modules/organization/application/ports'
import { App } from '../App'

vi.mock('virtual:pwa-register/react', () => ({
  useRegisterSW: () => ({
    needRefresh: [false, vi.fn()],
    offlineReady: [false, vi.fn()],
    updateServiceWorker: vi.fn(),
  }),
}))

const user = { id: 'u1', name: 'Олена Коваль', email: 'olena@example.com', avatarUrl: '' }
const authApi: AuthApi = { me: () => Promise.resolve(user), logout: () => Promise.resolve() }
const organizationApi: OrganizationApi = {
  get: () =>
    Promise.resolve({
      id: 'o1',
      name: 'Студія Ліна',
      currency: 'UAH',
      timezone: 'Europe/Kyiv',
      createdAt: '2026-12-01T09:00:00Z',
    }),
  create: () => Promise.reject(new Error('unexpected')),
  update: () => Promise.reject(new Error('unexpected')),
}

function Location() {
  return <output data-testid="location">{useLocation().pathname}</output>
}

function renderAt(path: string, auth: AuthApi = authApi) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <App
        config={{ environment: 'production' }}
        healthApi={{ isAlive: () => Promise.resolve(true) }}
        authApi={auth}
        organizationApi={organizationApi}
      />
      <Location />
    </MemoryRouter>,
  )
}

const nav = () => screen.findByRole('navigation', { name: 'Розділи' })

describe('workspace', () => {
  it('shows the organization and five sections in order', async () => {
    renderAt('/people')
    const links = within(await nav()).getAllByRole('link')
    expect(links.map((l) => l.textContent)).toEqual([
      'Календар',
      'Люди',
      'Послуги',
      'Склад',
      'Продажі',
    ])
    expect(links.map((l) => l.getAttribute('href'))).toEqual([
      '/calendar',
      '/people',
      '/services',
      '/storage',
      '/sales',
    ])
    expect(within(screen.getByRole('banner')).getByText('Студія Ліна')).toBeInTheDocument()
  })

  it('marks the active section', async () => {
    renderAt('/storage')
    const active = within(await nav()).getByRole('link', { current: 'page' })
    expect(active).toHaveTextContent('Склад')
    expect(screen.getByRole('heading', { name: 'Склад' })).toBeInTheDocument()
  })

  it('redirects / to the calendar', async () => {
    renderAt('/')
    expect(await screen.findByRole('heading', { name: 'Календар' })).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent('/calendar')
  })

  it('navigates between sections', async () => {
    renderAt('/calendar')
    await userEvent.click(within(await nav()).getByRole('link', { name: 'Продажі' }))
    expect(await screen.findByRole('heading', { name: 'Продажі' })).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent('/sales')
  })

  it('shows "Сторінку не знайдено" for an unknown address', async () => {
    renderAt('/unknown')
    expect(await screen.findByRole('heading', { name: 'Сторінку не знайдено' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'До календаря' })).toHaveAttribute('href', '/calendar')
    expect(await nav()).toBeInTheDocument()
  })

  it('links the organization name to its settings', async () => {
    renderAt('/people')
    await userEvent.click(
      await within(screen.getByRole('banner')).findByRole('link', { name: 'Студія Ліна' }),
    )
    expect(
      await screen.findByRole('heading', { name: 'Налаштування організації' }),
    ).toBeInTheDocument()
  })

  it('keeps navigation working offline and shows the offline state in the section', async () => {
    let online = false
    const flaky: AuthApi = {
      me: () => (online ? Promise.resolve(user) : Promise.reject(new NetworkError('offline'))),
      logout: () => Promise.resolve(),
    }
    renderAt('/people', flaky)

    expect(await screen.findByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Повторити' })).toBeInTheDocument()
    await userEvent.click(within(await nav()).getByRole('link', { name: 'Склад' }))
    expect(screen.getByTestId('location')).toHaveTextContent('/storage')
    expect(screen.getByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()

    online = true
    await userEvent.click(screen.getByRole('button', { name: 'Повторити' }))
    expect(await screen.findByRole('heading', { name: 'Склад' })).toBeInTheDocument()
  })
})
