// Test fixtures shared by the organization UI tests (not used by the app).
/* eslint-disable react-refresh/only-export-components */
import { render } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter, useLocation } from 'react-router'
import { fetchAuthApi } from '../../auth/infrastructure/fetchAuthApi'
import { AuthProvider, RequireAuth } from '../../auth/ui/AuthGate'
import { fetchOrganizationApi } from '../infrastructure/fetchOrganizationApi'
import { OrganizationProvider, RequireOrganization } from './OrganizationGate'
import { useOrganization } from './organizationContext'

export const olena = { id: 'u1', name: 'Олена Коваль', email: 'olena@example.com', avatarUrl: '' }
export const studio = {
  id: 'o1',
  name: 'Студія Ліна',
  currency: 'EUR',
  timezone: 'Europe/Warsaw',
  createdAt: '2026-12-01T09:00:00Z',
}

function Child() {
  const { organization } = useOrganization()
  return (
    <p>
      {organization.name} на {useLocation().pathname}
    </p>
  )
}

export function renderWorkspace(path = '/service/people', child: ReactNode = <Child />) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider api={fetchAuthApi}>
        <OrganizationProvider api={fetchOrganizationApi}>
          <RequireAuth>
            <RequireOrganization>{child}</RequireOrganization>
          </RequireAuth>
        </OrganizationProvider>
      </AuthProvider>
    </MemoryRouter>,
  )
}
