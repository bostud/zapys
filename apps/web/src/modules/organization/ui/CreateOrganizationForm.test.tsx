import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fakeAnalytics } from '../../../test/fakeAnalytics'
import { apiUrl, server } from '../../../test/msw'
import { AnalyticsProvider } from '../../analytics/ui/AnalyticsProvider'
import type { OrganizationApi } from '../application/ports'
import { CreateOrganizationForm } from './CreateOrganizationForm'
import { olena, renderWorkspace, studio } from './testKit'

function withoutOrganization() {
  server.use(
    http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
    http.get(apiUrl('/api/organization'), () =>
      HttpResponse.json({ error: { code: 'organization_not_found' } }, { status: 404 }),
    ),
  )
}

function browserZone(zone: string) {
  const real = Intl.DateTimeFormat.prototype.resolvedOptions
  vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockImplementation(function (
    this: Intl.DateTimeFormat,
  ) {
    return { ...real.call(this), timeZone: zone }
  })
}

afterEach(() => vi.restoreAllMocks())

describe('CreateOrganizationForm', () => {
  it("defaults to UAH and the browser's time zone, and warns the currency is final", async () => {
    browserZone('Europe/Warsaw')
    withoutOrganization()
    renderWorkspace()

    expect(await screen.findByLabelText('Валюта')).toHaveValue('UAH')
    expect(screen.getByLabelText('Часовий пояс')).toHaveValue('Europe/Warsaw')
    expect(screen.getByText(/валюту не можна буде змінити/i)).toBeInTheDocument()
  })

  it('shows field errors from the API and keeps what was typed', async () => {
    withoutOrganization()
    server.use(
      http.post(apiUrl('/api/organization'), () =>
        HttpResponse.json(
          {
            error: {
              code: 'validation_failed',
              message: 'Перевірте введені дані',
              fields: [
                { field: 'name', code: 'too_long' },
                { field: 'timezone', code: 'invalid' },
              ],
            },
          },
          { status: 422 },
        ),
      ),
    )
    renderWorkspace()

    const name = await screen.findByLabelText('Назва')
    await userEvent.type(name, 'Дуже довга назва')
    await userEvent.selectOptions(screen.getByLabelText('Валюта'), 'EUR')
    await userEvent.click(screen.getByRole('button', { name: 'Створити' }))

    expect(await screen.findByText('Назва довша за 100 символів')).toBeInTheDocument()
    expect(screen.getByText('Оберіть часовий пояс зі списку')).toBeInTheDocument()
    expect(name).toHaveValue('Дуже довга назва')
    expect(name).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('Валюта')).toHaveValue('EUR')
  })

  it('creates the organization and opens the requested route', async () => {
    browserZone('Europe/Kyiv')
    withoutOrganization()
    let sent: unknown
    server.use(
      http.post(apiUrl('/api/organization'), async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json(
          { ...studio, currency: 'PLN', timezone: 'Europe/Kyiv' },
          { status: 201 },
        )
      }),
    )
    renderWorkspace('/service/calendar')

    await userEvent.type(await screen.findByLabelText('Назва'), '  Студія Ліна ')
    await userEvent.selectOptions(screen.getByLabelText('Валюта'), 'PLN')
    await userEvent.click(screen.getByRole('button', { name: 'Створити' }))

    expect(await screen.findByText('Студія Ліна на /service/calendar')).toBeInTheDocument()
    expect(sent).toEqual({ name: 'Студія Ліна', currency: 'PLN', timezone: 'Europe/Kyiv' })
  })

  it('lists all supported currencies', async () => {
    withoutOrganization()
    renderWorkspace()
    const select = await screen.findByLabelText('Валюта')
    expect(
      within(select)
        .getAllByRole('option')
        .map((o) => o.getAttribute('value')),
    ).toEqual(['UAH', 'USD', 'EUR', 'PLN'])
  })
})

describe('CreateOrganizationForm analytics (usage-analytics spec «Ключові події»)', () => {
  function renderForm(create: OrganizationApi['create']) {
    const analytics = fakeAnalytics('granted')
    const onCreated = vi.fn()
    const api: OrganizationApi = {
      get: () => Promise.resolve(null),
      create,
      update: () => Promise.reject(new Error('unexpected')),
    }
    render(
      <AnalyticsProvider analytics={analytics}>
        <CreateOrganizationForm api={api} onCreated={onCreated} />
      </AnalyticsProvider>,
    )
    return { analytics, onCreated }
  }

  async function submit() {
    await userEvent.type(screen.getByLabelText('Назва'), 'Студія Ліна')
    await userEvent.click(screen.getByRole('button', { name: /створити/i }))
  }

  it('sends organization_created once the organization exists', async () => {
    const { analytics, onCreated } = renderForm(() => Promise.resolve(studio))
    await submit()
    await waitFor(() => expect(onCreated).toHaveBeenCalledWith(studio))
    expect(analytics.event.mock.calls).toEqual([['organization_created']])
  })

  it('sends nothing when creating fails', async () => {
    const { analytics } = renderForm(() => Promise.reject(new Error('boom')))
    await submit()
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(analytics.event).not.toHaveBeenCalled()
  })
})
