import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { SignInPage } from './SignInPage'

describe('SignInPage', () => {
  it('links to the API sign-in start with the current path as returnTo', () => {
    render(<SignInPage returnTo="/calendar?view=week" error={null} />)
    expect(screen.getByRole('link', { name: 'Увійти через Google' })).toHaveAttribute(
      'href',
      '/api/auth/google/start?returnTo=%2Fcalendar%3Fview%3Dweek',
    )
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it.each([
    ['cancelled', /вхід скасовано/i],
    ['email_unverified', /email .* не підтверджено/i],
    ['failed', /не вдалося увійти/i],
    ['something_new', /не вдалося увійти/i],
  ])('explains ?error=%s', (code, message) => {
    render(<SignInPage returnTo="/" error={code} />)
    expect(screen.getByRole('alert')).toHaveTextContent(message)
  })
})
