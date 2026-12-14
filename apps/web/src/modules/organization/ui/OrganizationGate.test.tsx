import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import { olena, renderWorkspace, studio } from './testKit'

describe('OrganizationGate', () => {
  it('shows onboarding to a user without an organization', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.get(apiUrl('/api/organization'), () =>
        HttpResponse.json({ error: { code: 'organization_not_found' } }, { status: 404 }),
      ),
    )
    renderWorkspace()

    expect(await screen.findByRole('heading', { name: 'Створіть організацію' })).toBeInTheDocument()
    expect(screen.queryByText(/на \/service\/people/)).not.toBeInTheDocument()
  })

  it('renders the route for a user with an organization', async () => {
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.get(apiUrl('/api/organization'), () => HttpResponse.json(studio)),
    )
    renderWorkspace()

    expect(await screen.findByText('Студія Ліна на /service/people')).toBeInTheDocument()
  })

  it('does not ask for an organization before sign-in', async () => {
    let asked = false
    server.use(
      http.get(apiUrl('/api/me'), () => new HttpResponse(null, { status: 401 })),
      http.get(apiUrl('/api/organization'), () => {
        asked = true
        return new HttpResponse(null, { status: 401 })
      }),
    )
    renderWorkspace()

    await screen.findByRole('link', { name: 'Увійти через Google' })
    expect(asked).toBe(false)
  })

  it('offers a retry when the organization cannot be loaded', async () => {
    let calls = 0
    server.use(
      http.get(apiUrl('/api/me'), () => HttpResponse.json(olena)),
      http.get(apiUrl('/api/organization'), () => {
        calls++
        return calls === 1 ? HttpResponse.error() : HttpResponse.json(studio)
      }),
    )
    renderWorkspace()

    const retry = await screen.findByRole('button', { name: 'Спробувати знову' })
    retry.click()
    expect(await screen.findByText('Студія Ліна на /service/people')).toBeInTheDocument()
  })
})
