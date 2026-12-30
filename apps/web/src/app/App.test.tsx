import { act, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { ConfigError } from '../config'
import type { AuthApi } from '../modules/auth/application/ports'
import type { OrganizationApi } from '../modules/organization/application/ports'
import type { StatsApi } from '../modules/stats/application/ports'
import { ApiError, NetworkError } from '../shared/api/client'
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

const totals: StatsApi = {
  portal: () => Promise.resolve({ users: 1234, organizations: 87, records: 15020 }),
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

function Location() {
  const { pathname, search } = useLocation()
  return <span data-testid="location">{pathname + search}</span>
}

function renderApp(props: Partial<Parameters<typeof App>[0]> = {}, path = '/service') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <App
        config={{ environment: 'production' }}
        healthApi={alive}
        authApi={signedIn}
        organizationApi={hasOrganization}
        statsApi={totals}
        {...props}
      />
      <Location />
    </MemoryRouter>,
  )
}

describe('App', () => {
  it('renders the shell with the connection indicator and the user menu', async () => {
    renderApp()
    expect(screen.getByRole('heading', { name: 'Zapys' })).toBeInTheDocument()
    // Connected: the indicator is there for screen readers but says nothing.
    await waitFor(() =>
      expect(document.querySelector('.connection')).toHaveAttribute('data-status', 'online'),
    )
    expect(document.querySelector('.connection')).toBeEmptyDOMElement()
    expect(await screen.findByRole('button', { name: 'Вийти' })).toBeInTheDocument()
  })

  it('opens the service page in a new tab from the «Zapys» name in the header', () => {
    renderApp({}, '/service/storage')
    const brand = screen.getByRole('heading', { name: 'Zapys', level: 1 })
    const link = within(brand).getByRole('link', { name: 'Zapys' })
    expect(link).toHaveAttribute('href', '/')
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener')
    expect(link).toHaveAccessibleDescription('Відкриється в новій вкладці')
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
    renderApp({}, '/service/settings')
    expect(
      await screen.findByRole('heading', { name: 'Налаштування організації' }),
    ).toBeInTheDocument()
  })

  it('asks to sign in without a session', async () => {
    renderApp({ authApi: signedOut }, '/service/calendar')
    expect(await screen.findByRole('link', { name: 'Увійти через Google' })).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fservice%2Fcalendar',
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

describe('App addresses', () => {
  const google = () => screen.findByRole('link', { name: 'Увійти через Google' })

  it('shows the service page at / to a guest, signing in to the workspace', async () => {
    renderApp({ authApi: signedOut }, '/')
    expect(await google()).toHaveAttribute('href', '/api/auth/google/start?returnTo=%2Fservice')
    expect(screen.getByRole('heading', { name: 'Як почати' })).toBeInTheDocument()
  })

  it('shows the service page at / to a signed-in user, with a way into the workspace', async () => {
    renderApp({}, '/')
    expect(await screen.findByRole('link', { name: 'Відкрити Zapys' })).toHaveAttribute(
      'href',
      '/service',
    )
    expect(screen.queryByRole('link', { name: 'Увійти через Google' })).not.toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'Розділи' })).not.toBeInTheDocument()
  })

  it('shows the home page with module tiles at /service', async () => {
    renderApp({}, '/service')
    expect(await screen.findByRole('list', { name: 'Модулі' })).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent(/^\/service$/)
  })

  it('shows the service page to a guest on a workspace address and returns there', async () => {
    renderApp({ authApi: signedOut }, '/service/people')
    expect(await google()).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fservice%2Fpeople',
    )
  })

  it.each([
    ['/calendar?view=week', '/service/calendar?view=week'],
    ['/people/p1/edit', '/service/people/p1/edit'],
    ['/settings', '/service/settings'],
  ])('moves the former address %s to %s', async (from, to) => {
    renderApp({}, from)
    await screen.findByRole('navigation', { name: 'Розділи' })
    expect(screen.getByTestId('location')).toHaveTextContent(to)
  })

  it('shows "Сторінку не знайдено" with a link to the service page for an unknown address', async () => {
    renderApp({ authApi: signedOut }, '/unknown')
    expect(await screen.findByRole('heading', { name: 'Сторінку не знайдено' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'На головну' })).toHaveAttribute('href', '/')
  })
})

// service-landing spec «Портал у цифрах».
describe('App portal totals', () => {
  const block = () => screen.findByRole('region', { name: 'Zapys у цифрах' })

  it.each([
    ['a guest at /', signedOut, '/'],
    ['a guest on a workspace address', signedOut, '/service/people'],
    ['a signed-in user at /', signedIn, '/'],
  ])('are shown to %s', async (_, authApi, path) => {
    renderApp({ authApi }, path)
    expect(within(await block()).getByText('Записів')).toBeInTheDocument()
    // Testing Library reads the non-breaking space as a plain one.
    expect(await screen.findByText('15 020')).toBeInTheDocument()
  })

  it('stay out of the workspace', async () => {
    renderApp({}, '/service')
    await screen.findByRole('list', { name: 'Модулі' })
    expect(screen.queryByRole('region', { name: 'Zapys у цифрах' })).not.toBeInTheDocument()
  })

  it('stand between the main button and «Як почати»', async () => {
    renderApp({ authApi: signedOut }, '/')
    const follows = (a: Element, b: Element) =>
      Boolean(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)
    const stats = await block()
    expect(follows(screen.getByRole('link', { name: /Увійти|Відкрити/ }), stats)).toBe(true)
    expect(follows(stats, screen.getByRole('heading', { name: 'Як почати' }))).toBe(true)
  })

  it('arrive even if the session turns out to be missing after they were asked for', async () => {
    let answerTotals: (totals: Awaited<ReturnType<StatsApi['portal']>>) => void = () => {}
    let answerSession: (user: null) => void = () => {}
    renderApp(
      {
        authApi: { ...signedOut, me: () => new Promise((resolve) => (answerSession = resolve)) },
        statsApi: { portal: () => new Promise((resolve) => (answerTotals = resolve)) },
      },
      '/',
    )
    await block()
    await act(async () => answerSession(null))
    expect(await screen.findByRole('link', { name: 'Увійти через Google' })).toBeInTheDocument()
    await act(async () => answerTotals({ users: 3, organizations: 2, records: 5 }))
    expect(within(await block()).getByText('5')).toBeInTheDocument()
  })

  it('leave the rest of the page alone when they fail', async () => {
    const failing = { portal: () => Promise.reject(new ApiError(500, 'internal', '')) }
    renderApp({ authApi: signedOut, statsApi: failing }, '/')
    expect(await screen.findByRole('link', { name: 'Увійти через Google' })).toBeInTheDocument()
    await waitFor(() =>
      expect(screen.queryByRole('region', { name: 'Zapys у цифрах' })).not.toBeInTheDocument(),
    )
    expect(screen.getByRole('heading', { name: 'Як почати' })).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})

// theme-preference spec «Вибір теми»: the theme button is in the header with
// and without a session.
describe('App theme button', () => {
  it.each([
    ['signed out, on the sign-in page', signedOut, '/'],
    ['signed in, in the workspace', signedIn, '/service'],
  ])('is in the header %s', async (_, authApi, path) => {
    renderApp({ authApi }, path)
    const header = screen.getByRole('banner')
    expect(await within(header).findByRole('button', { name: 'Тема' })).toBeInTheDocument()
  })
})
