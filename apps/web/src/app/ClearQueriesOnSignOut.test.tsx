import { QueryClient } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { AuthApi } from '../modules/auth/application/ports'
import { AuthProvider } from '../modules/auth/ui/AuthGate'
import { useAuthState } from '../modules/auth/ui/authContext'
import { UserMenu } from '../modules/auth/ui/UserMenu'
import { ClearQueriesOnSignOut } from './ClearQueriesOnSignOut'

const user = { id: 'u1', name: 'Олена', email: 'o@example.com', avatarUrl: '' }
const api: AuthApi = { me: () => Promise.resolve(user), logout: () => Promise.resolve() }

function SignedOutMarker() {
  return useAuthState().kind === 'signedOut' ? <p>вийшли</p> : null
}

describe('ClearQueriesOnSignOut', () => {
  it("drops the previous user's cached data on sign-out", async () => {
    const client = new QueryClient()
    client.setQueryData(['people'], ['Олена'])
    render(
      <AuthProvider api={api}>
        <ClearQueriesOnSignOut client={client} />
        <UserMenu />
        <SignedOutMarker />
      </AuthProvider>,
    )

    await userEvent.click(await screen.findByRole('button', { name: 'Вийти' }))
    await screen.findByText('вийшли')
    expect(client.getQueryData(['people'])).toBeUndefined()
  })

  it('keeps data while signed in', async () => {
    const client = new QueryClient()
    client.setQueryData(['people'], ['Олена'])
    render(
      <AuthProvider api={api}>
        <ClearQueriesOnSignOut client={client} />
        <UserMenu />
      </AuthProvider>,
    )
    await screen.findByRole('button', { name: 'Вийти' })
    expect(client.getQueryData(['people'])).toEqual(['Олена'])
  })
})
