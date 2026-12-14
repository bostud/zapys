import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import { olena, renderWorkspace, studio } from './testKit'
import { OrganizationName } from './OrganizationName'
import { OrganizationSettingsPage } from './OrganizationSettingsPage'

function page() {
  return (
    <>
      <header>
        <OrganizationName />
      </header>
      <OrganizationSettingsPage />
    </>
  )
}

describe('OrganizationSettingsPage', () => {
  it('renames the organization and updates the header without a reload', async () => {
    let sent: unknown
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.get(apiUrl('/api/organization'), () => HttpResponse.json(studio)),
      http.patch(apiUrl('/api/organization'), async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ ...studio, name: 'Ліна Студіо', timezone: 'Europe/Berlin' })
      }),
    )
    renderWorkspace('/service/settings', page())

    const name = await screen.findByLabelText('Назва')
    expect(screen.getByRole('banner')).toHaveTextContent('Студія Ліна')

    await userEvent.clear(name)
    await userEvent.type(name, 'Ліна Студіо')
    await userEvent.selectOptions(screen.getByLabelText('Часовий пояс'), 'Europe/Berlin')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByText('Збережено')).toBeInTheDocument()
    expect(screen.getByRole('banner')).toHaveTextContent('Ліна Студіо')
    expect(sent).toEqual({ name: 'Ліна Студіо', timezone: 'Europe/Berlin' })
  })

  it('shows the currency read-only', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.get(apiUrl('/api/organization'), () => HttpResponse.json(studio)),
    )
    renderWorkspace('/service/settings', page())

    const currency = await screen.findByLabelText('Валюта')
    expect(currency).toHaveValue('EUR')
    expect(currency).toHaveAttribute('readonly')
  })

  it('shows field errors', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.get(apiUrl('/api/organization'), () => HttpResponse.json(studio)),
      http.patch(apiUrl('/api/organization'), () =>
        HttpResponse.json(
          { error: { code: 'validation_failed', fields: [{ field: 'name', code: 'required' }] } },
          { status: 422 },
        ),
      ),
    )
    renderWorkspace('/service/settings', page())

    await userEvent.clear(await screen.findByLabelText('Назва'))
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByText('Вкажіть назву')).toBeInTheDocument()
    expect(screen.getByRole('banner')).toHaveTextContent('Студія Ліна')
  })
})
