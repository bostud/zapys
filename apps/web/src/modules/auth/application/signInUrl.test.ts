import { describe, expect, it } from 'vitest'
import { safeReturnTo, signInUrl } from './signInUrl'

describe('signInUrl', () => {
  it('encodes the return path', () => {
    expect(signInUrl('/service/people?q=Олена')).toBe(
      `/api/auth/google/start?returnTo=${encodeURIComponent('/service/people?q=Олена')}`,
    )
  })
})

describe('safeReturnTo', () => {
  it.each(['/', '/service/calendar?view=week', '/service/people/42#notes'])(
    'keeps portal path %s',
    (p) => {
      expect(safeReturnTo(p)).toBe(p)
    },
  )

  it.each([
    null,
    '',
    'https://evil.example/',
    '//evil.example/',
    '/\\evil.example',
    'calendar',
    '/api/me',
    '/api',
    '/sign-in?returnTo=%2F',
    '/a\nb',
  ])('falls back to / for %j', (p) => {
    expect(safeReturnTo(p)).toBe('/')
  })
})
