// «login» after the return from Google, and only then (usage-analytics spec
// «Ключові події»).
import { render, screen, waitFor } from '@testing-library/react'
import { StrictMode } from 'react'
import { MemoryRouter } from 'react-router'
import { beforeEach, describe, expect, it } from 'vitest'
import { fakeAnalytics } from '../../../test/fakeAnalytics'
import { AnalyticsProvider } from '../../analytics/ui/AnalyticsProvider'
import type { AuthApi } from '../application/ports'
import { AuthProvider } from './AuthGate'
import { useAuthContext } from './authContext'
import { SignInPage } from './SignInPage'

const KEY = 'zapys.analytics.login-pending'
const olena = { id: 'u1', name: 'Олена Коваль', email: 'olena@example.com', avatarUrl: '' }
const signedIn: AuthApi = { me: () => Promise.resolve(olena), logout: () => Promise.resolve() }
const signedOut: AuthApi = { me: () => Promise.resolve(null), logout: () => Promise.resolve() }

function Kind() {
  return <p>{useAuthContext().state.kind}</p>
}

function renderSession(api: AuthApi) {
  const analytics = fakeAnalytics('granted')
  render(
    <StrictMode>
      <AnalyticsProvider analytics={analytics}>
        <AuthProvider api={api}>
          <Kind />
        </AuthProvider>
      </AnalyticsProvider>
    </StrictMode>,
  )
  return analytics
}

beforeEach(() => sessionStorage.clear())

describe('login event', () => {
  it('the Google button marks a sign-in as pending', () => {
    render(
      <MemoryRouter>
        <SignInPage returnTo="/service" error={null} />
      </MemoryRouter>,
    )
    const link = screen.getByRole('link', { name: 'Увійти через Google' })
    // jsdom does not navigate; the click handler still runs.
    link.addEventListener('click', (e) => e.preventDefault())
    link.click()
    expect(sessionStorage.getItem(KEY)).not.toBeNull()
  })

  it('is sent once when the user is back with a session', async () => {
    sessionStorage.setItem(KEY, '1')
    const analytics = renderSession(signedIn)
    await screen.findByText('signedIn')
    await waitFor(() => expect(analytics.event.mock.calls).toEqual([['login']]))
    expect(sessionStorage.getItem(KEY)).toBeNull()
  })

  it('is not sent on a reload with an existing session', async () => {
    const analytics = renderSession(signedIn)
    await screen.findByText('signedIn')
    expect(analytics.event).not.toHaveBeenCalled()
  })

  it('is not sent to a guest back from a cancelled sign-in, and the marker goes', async () => {
    sessionStorage.setItem(KEY, '1')
    const analytics = renderSession(signedOut)
    await screen.findByText('signedOut')
    await waitFor(() => expect(sessionStorage.getItem(KEY)).toBeNull())
    expect(analytics.event).not.toHaveBeenCalled()
  })
})
