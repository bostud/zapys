import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { ConfigError } from '../config'
import type { AuthApi } from '../modules/auth/application/ports'
import type { OrganizationApi } from '../modules/organization/application/ports'
import { NetworkError } from '../shared/api/client'
import { App } from './App'

vi.mock('virtual:pwa-register/react', () => ({
  useRegisterSW: () => ({
    needRefresh: [false, vi.fn()],
    offlineReady: [false, vi.fn()],
    updateServiceWorker: vi.fn(),
  }),
}))

const alive = { isAlive: () => Promise.resolve(true) }
const down = { isAlive: () => Promise.resolve(false) }
const olena = { id: 'u1', name: 'Олена Коваль', email: 'olena@example.com', avatarUrl: '' }
const signedIn: AuthApi = { me: () => Promise.resolve(olena), logout: () => Promise.resolve() }
const signedOut: AuthApi = { me: () => Promise.resolve(null), logout: () => Promise.resolve() }
const offline: AuthApi = {
  me: () => Promise.reject(new NetworkError('offline')),
  logout: () => Promise.resolve(),
}

const studio = {
  id: 'o1',
  name: 'Студія Ліна',
  currency: 'UAH',
  timezone: 'Europe/Kyiv',
  createdAt: '2026-12-01T09:00:00Z',
}
const hasOrganization: OrganizationApi = {
  get: () => Promise.resolve(studio),
  create: () => Promise.reject(new Error('unexpected')),
  update: () => Promise.reject(new Error('unexpected')),
}
const noOrganization: OrganizationApi = { ...hasOrganization, get: () => Promise.resolve(null) }

function renderApp(props: Partial<Parameters<typeof App>[0]> = {}, path = '/') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <App
        config={{ environment: 'production' }}
        healthApi={alive}
        authApi={signedIn}
        organizationApi={hasOrganization}
        {...props}
      />
    </MemoryRouter>,
  )
}

describe('App', () => {
  it('renders the shell with the connection indicator and the user menu', async () => {
    renderApp()
    expect(screen.getByRole('heading', { name: 'Zapys' })).toBeInTheDocument()
    expect(await screen.findByText("з'єднано")).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Вийти' })).toBeInTheDocument()
  })

  it('shows the organization name in the header', async () => {
    renderApp()
    expect(await within(screen.getByRole('banner')).findByText('Студія Ліна')).toBeInTheDocument()
  })

  it('asks a new user to create an organization', async () => {
    renderApp({ organizationApi: noOrganization })
    expect(await screen.findByRole('heading', { name: 'Створіть організацію' })).toBeInTheDocument()
  })

  it('opens organization settings on /settings', async () => {
    renderApp({}, '/settings')
    expect(
      await screen.findByRole('heading', { name: 'Налаштування організації' }),
    ).toBeInTheDocument()
  })

  it('asks to sign in without a session', async () => {
    renderApp({ authApi: signedOut }, '/calendar')
    expect(await screen.findByRole('link', { name: 'Увійти через Google' })).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fcalendar',
    )
  })

  it('keeps the shell usable offline', async () => {
    renderApp({ authApi: offline, healthApi: down })
    expect(screen.getByRole('heading', { name: 'Zapys' })).toBeInTheDocument()
    expect(await screen.findByText("немає з'єднання")).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()
  })

  it('shows the environment badge outside production', () => {
    renderApp({ config: { environment: 'staging' } })
    expect(screen.getByText('staging')).toBeInTheDocument()
  })

  it('hides the environment badge in production', () => {
    renderApp()
    expect(screen.queryByText('production')).not.toBeInTheDocument()
  })

  it('shows a configuration error screen for invalid runtime config', () => {
    renderApp({ config: new ConfigError('environment must be one of …') })
    expect(screen.getByRole('alert')).toHaveTextContent(/конфігурац/i)
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })
})
