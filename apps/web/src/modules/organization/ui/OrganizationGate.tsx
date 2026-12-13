import { type ReactNode, useCallback, useEffect, useState } from 'react'
import { NetworkError } from '../../../shared/api/client'
import { useAuthState } from '../../auth/ui/authContext'
import type { OrganizationApi } from '../application/ports'
import type { Organization } from '../domain/organization'
import { CreateOrganizationForm } from './CreateOrganizationForm'
import {
  OrganizationContext,
  type OrganizationState,
  useOrganizationContext,
} from './organizationContext'

/** Loads the signed-in user's organization for the whole shell. */
export function OrganizationProvider({
  api,
  children,
}: {
  api: OrganizationApi
  children: ReactNode
}) {
  const auth = useAuthState()
  const [attempt, setAttempt] = useState(0)
  // One load per signed-in user and retry; a result for an older key is stale.
  const key = auth.kind === 'signedIn' ? `${auth.user.id}#${attempt}` : null
  const [loaded, setLoaded] = useState<{ key: string; state: OrganizationState } | null>(null)

  useEffect(() => {
    if (!key) return
    let active = true
    api.get().then(
      (organization) => {
        if (active)
          setLoaded({
            key,
            state: organization ? { kind: 'ready', organization } : { kind: 'missing' },
          })
      },
      (err: unknown) => {
        // 401 is handled by the auth gate; anything else gets a retry.
        if (active)
          setLoaded({ key, state: { kind: err instanceof NetworkError ? 'offline' : 'failed' } })
      },
    )
    return () => {
      active = false
    }
  }, [api, key])

  const state: OrganizationState = !key
    ? { kind: 'idle' }
    : loaded?.key === key
      ? loaded.state
      : { kind: 'loading' }

  const retry = useCallback(() => setAttempt((n) => n + 1), [])

  // Offline: load again as soon as the browser is back online.
  const offline = state.kind === 'offline'
  useEffect(() => {
    if (!offline) return
    window.addEventListener('online', retry)
    return () => window.removeEventListener('online', retry)
  }, [offline, retry])
  const set = useCallback(
    (organization: Organization) => {
      if (key) setLoaded({ key, state: { kind: 'ready', organization } })
    },
    [key],
  )

  return (
    <OrganizationContext.Provider value={{ state, retry, set }}>
      {children}
    </OrganizationContext.Provider>
  )
}

type RequireOrganizationProps = {
  children: ReactNode
  /** Rendered when the organization cannot be loaded for lack of network. */
  offline?: (retry: () => void) => ReactNode
}

/** Renders children only once the user has an organization; onboarding otherwise. */
export function RequireOrganization({ children, offline }: RequireOrganizationProps) {
  const { state, retry, set } = useOrganizationContext()
  switch (state.kind) {
    case 'idle':
    case 'loading':
      return (
        <p className="auth-checking" aria-busy="true">
          Завантаження…
        </p>
      )
    case 'offline':
    case 'failed':
      if (state.kind === 'offline' && offline) return offline(retry)
      return (
        <section className="auth-offline">
          <h2>Не вдалося завантажити організацію</h2>
          <p>Перевірте з'єднання і спробуйте знову.</p>
          <button type="button" onClick={retry}>
            Спробувати знову
          </button>
        </section>
      )
    case 'missing':
      return <CreateOrganizationForm onCreated={set} />
    case 'ready':
      return children
  }
}
