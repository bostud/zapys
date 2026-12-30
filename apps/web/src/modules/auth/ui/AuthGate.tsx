import { type ReactNode, useCallback, useEffect, useLayoutEffect, useState } from 'react'
import { Navigate, useLocation, useSearchParams } from 'react-router'
import { NetworkError, onUnauthenticated } from '../../../shared/api/client'
import { SERVICE } from '../../../shared/routes'
import { ErrorState } from '../../../shared/ui/states'
import type { AuthApi } from '../application/ports'
import { safeReturnTo } from '../application/signInUrl'
import { AuthContext, type AuthState, SIGN_IN_PATH, useAuthContext } from './authContext'
import { SignInPage } from './SignInPage'

/** Holds the session state for the whole shell. */
export function AuthProvider({ api, children }: { api: AuthApi; children: ReactNode }) {
  const [state, setState] = useState<AuthState>({ kind: 'checking' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let active = true
    api.me().then(
      (user) => {
        if (active) setState(user ? { kind: 'signedIn', user } : { kind: 'signedOut' })
      },
      (err: unknown) => {
        // No answer about the session (401 is one: me() returns null): keep the
        // user out of the sign-in flow, they may well be signed in.
        if (active) setState({ kind: err instanceof NetworkError ? 'offline' : 'failed' })
      },
    )
    return () => {
      active = false
    }
  }, [api, attempt])

  // Offline: check again as soon as the browser is back online. A layout effect
  // subscribes in the same commit that shows the offline state; a passive effect
  // runs later and could miss an "online" event fired in between.
  const offline = state.kind === 'offline'
  useLayoutEffect(() => {
    if (!offline) return
    const again = () => {
      setState({ kind: 'checking' })
      setAttempt((n) => n + 1)
    }
    window.addEventListener('online', again)
    return () => window.removeEventListener('online', again)
  }, [offline])

  // Any API call answering 401 means the session is gone.
  useEffect(() => onUnauthenticated(() => setState({ kind: 'signedOut' })), [])

  const retry = useCallback(() => {
    setState({ kind: 'checking' })
    setAttempt((n) => n + 1)
  }, [])

  const signOut = useCallback(async () => {
    await api.logout()
    setState({ kind: 'signedOut' })
  }, [api])

  return <AuthContext.Provider value={{ state, retry, signOut }}>{children}</AuthContext.Provider>
}

type RequireAuthProps = {
  children: ReactNode
  /** Rendered instead of the built-in offline state, e.g. inside the workspace frame. */
  offline?: (retry: () => void) => ReactNode
  /** The portal's totals for the service page a guest sees. */
  stats?: ReactNode
}

/** Renders children only for a signed-in user; otherwise sign-in, offline or error state. */
export function RequireAuth({ children, offline, stats }: RequireAuthProps) {
  const { state, retry } = useAuthContext()
  const location = useLocation()
  const [params] = useSearchParams()
  const onSignInRoute = location.pathname === SIGN_IN_PATH
  // Sign-in without a requested address leads into the workspace.
  const back = safeReturnTo(params.get('returnTo') ?? SERVICE)
  const signInError = onSignInRoute ? params.get('error') : null

  switch (state.kind) {
    case 'checking':
      return (
        <p className="auth-checking" aria-busy="true">
          Завантаження…
        </p>
      )
    case 'offline':
      if (offline) return offline(retry)
      return (
        <section className="auth-offline">
          <h2>Немає з'єднання</h2>
          <p>Не вдалося зв'язатися із сервером. Перевірте інтернет і спробуйте знову.</p>
          <button type="button" onClick={retry}>
            Спробувати знову
          </button>
        </section>
      )
    case 'failed':
      // A sign-in that has just failed is explained on its own page, even when
      // the same trouble (a rate limit) keeps the session unknown.
      if (signInError) return <SignInPage returnTo={back} error={signInError} stats={stats} />
      return <ErrorState onRetry={retry} />
    case 'signedOut':
      return (
        <SignInPage
          returnTo={onSignInRoute ? back : location.pathname + location.search}
          error={signInError}
          stats={stats}
        />
      )
    case 'signedIn':
      return onSignInRoute ? <Navigate to={back} replace /> : children
  }
}

/**
 * The portal root "/": the service page for everyone. A guest signs in to the
 * workspace; anyone else (signed in, or not known yet) is led into it.
 */
export function ServiceLanding({ stats }: { stats?: ReactNode }) {
  const { state } = useAuthContext()
  return (
    <SignInPage
      returnTo={SERVICE}
      error={null}
      signedIn={state.kind !== 'signedOut'}
      stats={stats}
    />
  )
}

/** Provider and gate in one, for a standalone protected subtree. */
export function AuthGate({ api, children }: { api: AuthApi; children: ReactNode }) {
  return (
    <AuthProvider api={api}>
      <RequireAuth>{children}</RequireAuth>
    </AuthProvider>
  )
}
