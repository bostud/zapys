import { createContext, useContext } from 'react'
import type { User } from '../domain/user'

export type AuthState =
  | { kind: 'checking' }
  | { kind: 'offline' }
  /** The API answered, but not whether there is a session (e.g. 429 or 500). */
  | { kind: 'failed' }
  | { kind: 'signedOut' }
  | { kind: 'signedIn'; user: User }

type AuthContextValue = {
  state: AuthState
  retry: () => void
  signOut: () => Promise<void>
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export const SIGN_IN_PATH = '/sign-in'

export function useAuthContext(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('auth hooks must be used inside <AuthProvider>')
  return ctx
}

/** The session state, for UI shown regardless of sign-in (e.g. the header). */
export function useAuthState(): AuthState {
  return useAuthContext().state
}

/** The signed-in user; only inside <RequireAuth>. */
export function useAuth(): { user: User; signOut: () => Promise<void> } {
  const { state, signOut } = useAuthContext()
  if (state.kind !== 'signedIn') throw new Error('useAuth must be used inside <RequireAuth>')
  return { user: state.user, signOut }
}
