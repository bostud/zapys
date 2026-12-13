import { createContext, useContext } from 'react'
import type { Organization } from '../domain/organization'

export type OrganizationState =
  | { kind: 'idle' } // not signed in
  | { kind: 'loading' }
  | { kind: 'missing' }
  | { kind: 'offline' }
  | { kind: 'failed' }
  | { kind: 'ready'; organization: Organization }

export type OrganizationContextValue = {
  state: OrganizationState
  retry: () => void
  /** Replaces the organization after create/update, re-rendering the workspace. */
  set: (organization: Organization) => void
}

export const OrganizationContext = createContext<OrganizationContextValue | null>(null)

export function useOrganizationContext(): OrganizationContextValue {
  const ctx = useContext(OrganizationContext)
  if (!ctx) throw new Error('organization hooks must be used inside <OrganizationProvider>')
  return ctx
}

/** The current organization; only inside <RequireOrganization>. */
export function useOrganization(): {
  organization: Organization
  set: (organization: Organization) => void
} {
  const { state, set } = useOrganizationContext()
  if (state.kind !== 'ready')
    throw new Error('useOrganization must be used inside <RequireOrganization>')
  return { organization: state.organization, set }
}
