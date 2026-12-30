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
        statsApi={{ portal: () => Promise.resolve({ users: 0, organizations: 0, records: 0 }) }}
      />
      <Location />
    </MemoryRouter>,
  )
}

const nav = () => screen.findByRole('navigation', { name: 'Розділи' })

describe('workspace', () => {
  it('shows the organization and eight navigation items in order', async () => {
    renderAt('/service/people')
    const links = within(await nav()).getAllByRole('link')
    expect(links.map((l) => l.textContent)).toEqual([
      'Головна',
      'Календар',
      'Люди',
      'Послуги',
      'Склад',
      'Продажі',
      'Витрати',
      'Фінанси',
    ])
    expect(links.map((l) => l.getAttribute('href'))).toEqual([
      '/service',
      '/service/calendar',
      '/service/people',
      '/service/services',
      '/service/storage',
      '/service/sales',
      '/service/expenses',
      '/service/finance',
    ])
    expect(within(screen.getByRole('banner')).getByText('Студія Ліна')).toBeInTheDocument()
  })

  it('marks the active section', async () => {
    renderAt('/service/storage')
    const active = within(await nav()).getByRole('link', { current: 'page' })
    expect(active).toHaveTextContent('Склад')
    expect(screen.getByRole('heading', { name: 'Склад' })).toBeInTheDocument()
  })

  it.each([
    ['/service/expenses', 'Витрати'],
    ['/service/finance', 'Фінанси'],
  ])('opens %s directly', async (path, title) => {
    renderAt(path)
    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument()
    expect(within(await nav()).getByRole('link', { current: 'page' })).toHaveTextContent(title)
  })

  it('shows the home page at /service and marks «Головна» active', async () => {
    renderAt('/service')
    expect(await screen.findByRole('heading', { name: 'Головна' })).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent(/^\/service$/)
    const active = within(await nav()).getByRole('link', { current: 'page' })
    expect(active).toHaveTextContent('Головна')
  })

  it('marks only the open section, not «Головна», inside a section', async () => {
    renderAt('/service/people')
    const current = within(await nav()).getAllByRole('link', { current: 'page' })
    expect(current.map((l) => l.textContent)).toEqual(['Люди'])
  })

  it('navigates between sections', async () => {
    renderAt('/service/calendar')
    await userEvent.click(within(await nav()).getByRole('link', { name: 'Продажі' }))
    expect(await screen.findByRole('heading', { name: 'Продажі' })).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent('/service/sales')
  })

  it('shows "Сторінку не знайдено" for an unknown address', async () => {
    renderAt('/service/unknown')
    expect(await screen.findByRole('heading', { name: 'Сторінку не знайдено' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'На головну' })).toHaveAttribute('href', '/service')
    expect(await nav()).toBeInTheDocument()
  })

  it('links the organization name to the home page', async () => {
    renderAt('/service/storage')
    const name = await within(screen.getByRole('banner')).findByRole('link', {
      name: 'Студія Ліна',
    })
    expect(name).toHaveAttribute('href', '/service')
    await userEvent.click(name)
    expect(await screen.findByRole('heading', { name: 'Головна' })).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent(/^\/service$/)
  })

  it('opens the organization settings from the «Налаштування» tile, with a way back home', async () => {
    renderAt('/service')
    const modules = await screen.findByRole('list', { name: 'Модулі' })
    await userEvent.click(within(modules).getByRole('link', { name: /Налаштування/ }))
    expect(
      await screen.findByRole('heading', { name: 'Налаштування організації' }),
    ).toBeInTheDocument()
    expect(screen.getByLabelText('Назва')).toBeInTheDocument()
    expect(screen.getByLabelText('Часовий пояс')).toBeInTheDocument()
    expect(screen.getByLabelText('Валюта')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '← Головна' })).toHaveAttribute('href', '/service')
  })

  it.each([
    '/service/calendar',
    '/service/people',
    '/service/services',
    '/service/storage',
    '/service/sales',
    '/service/expenses',
    '/service/finance',
    '/service/people/new',
  ])('offers «← Головна» on the module page %s (shown on phones and tablets)', async (path) => {
    renderAt(path)
    const back = await screen.findByRole('link', { name: '← Головна' })
    expect(back).toHaveAttribute('href', '/service')
    expect(back).toHaveClass('back-home')
  })

  it('has no module «← Головна» on the home page, and only its own in the settings', async () => {
    renderAt('/service')
    await screen.findByRole('list', { name: 'Модулі' })
    expect(screen.queryByRole('link', { name: '← Головна' })).not.toBeInTheDocument()

    await userEvent.click(within(await nav()).getByRole('link', { name: 'Склад' }))
    await userEvent.click(await screen.findByRole('link', { name: '← Головна' }))
    expect(await screen.findByRole('list', { name: 'Модулі' })).toBeInTheDocument()
  })

  it('keeps a single «← Головна» in the organization settings', async () => {
    renderAt('/service/settings')
    await screen.findByRole('heading', { name: 'Налаштування організації' })
    expect(screen.getAllByRole('link', { name: '← Головна' })).toHaveLength(1)
  })

  it('keeps navigation working offline and shows the offline state in the section', async () => {
    let online = false
    const flaky: AuthApi = {
      me: () => (online ? Promise.resolve(user) : Promise.reject(new NetworkError('offline'))),
      logout: () => Promise.resolve(),
    }
    renderAt('/service/people', flaky)

    expect(await screen.findByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Повторити' })).toBeInTheDocument()
    await userEvent.click(within(await nav()).getByRole('link', { name: 'Склад' }))
    expect(screen.getByTestId('location')).toHaveTextContent('/service/storage')
    expect(screen.getByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()

    online = true
    await userEvent.click(screen.getByRole('button', { name: 'Повторити' }))
    expect(await screen.findByRole('heading', { name: 'Склад' })).toBeInTheDocument()
  })
})
