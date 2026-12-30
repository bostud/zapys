import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { SignInPage } from './SignInPage'

describe('SignInPage', () => {
  it('offers a signed-in user the way into the workspace instead of signing in', () => {
    render(
      <MemoryRouter>
        <SignInPage returnTo="/service" error={null} signedIn />
      </MemoryRouter>,
    )
    expect(screen.getByRole('link', { name: 'Відкрити Zapys' })).toHaveAttribute('href', '/service')
    expect(screen.queryByRole('link', { name: 'Увійти через Google' })).not.toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Як почати' })).toBeInTheDocument()
  })

  it('links to the API sign-in start with the current path as returnTo', () => {
    render(<SignInPage returnTo="/service/calendar?view=week" error={null} />)
    expect(screen.getByRole('link', { name: 'Увійти через Google' })).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fservice%2Fcalendar%3Fview%3Dweek',
    )
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it.each([
    ['cancelled', /вхід скасовано/i],
    ['email_unverified', /email .* не підтверджено/i],
    ['rate_limited', /забагато спроб/i],
    ['failed', /не вдалося увійти/i],
    ['something_new', /не вдалося увійти/i],
  ])('explains ?error=%s', (code, message) => {
    render(<SignInPage returnTo="/" error={code} />)
    expect(screen.getByRole('alert')).toHaveTextContent(message)
  })

  it('presents the service: its name, what it is for, and the sign-in button', () => {
    render(<SignInPage returnTo="/" error={null} />)
    expect(screen.getByRole('heading', { level: 2, name: 'Zapys' })).toBeInTheDocument()
    expect(screen.getByText(/календар записів/i)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Увійти через Google' })).toBeInTheDocument()
  })

  it('shows a sign-in error above the button', () => {
    render(<SignInPage returnTo="/" error="failed" />)
    const alert = screen.getByRole('alert')
    const button = screen.getByRole('link', { name: 'Увійти через Google' })
    expect(alert.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('explains how to start in four numbered steps (service-landing spec)', () => {
    render(<SignInPage returnTo="/" error={null} />)
    const start = screen.getByRole('region', { name: 'Як почати' })
    const steps = within(within(start).getByRole('list')).getAllByRole('listitem')
    expect(within(start).getByRole('list').tagName).toBe('OL')
    expect(steps.map((s) => within(s).getByRole('heading').textContent)).toEqual([
      'Увійдіть через Google',
      'Створіть організацію',
      'Додайте послуги',
      'Запишіть людей у календар',
    ])
    expect(steps[0]).toHaveTextContent(/створюється під час першого входу/)
    expect(steps[1]).toHaveTextContent(/назва, часовий пояс і валюта/i)
    expect(steps[2]).toHaveTextContent(/назва, ціна і тривалість/i)
    expect(steps[3]).toHaveTextContent(/натисніть на вільний час/i)
  })
})
