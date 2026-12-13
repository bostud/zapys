import type { QueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { useAuthState } from '../modules/auth/ui/authContext'

/** Forgets all server data when the session ends, so the next user never sees it. */
export function ClearQueriesOnSignOut({ client }: { client: QueryClient }) {
  const signedOut = useAuthState().kind === 'signedOut'
  useEffect(() => {
    if (signedOut) client.clear()
  }, [signedOut, client])
  return null
}
