import { QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import type { AppConfig, ConfigError } from '../config'
import type { AuthApi } from '../modules/auth/application/ports'
import { AuthProvider, RequireAuth } from '../modules/auth/ui/AuthGate'
import { UserMenu } from '../modules/auth/ui/UserMenu'
import type { HealthApi } from '../modules/connection/application/ports'
import { ConnectionIndicator } from '../modules/connection/ui/ConnectionIndicator'
import type { OrganizationApi } from '../modules/organization/application/ports'
import {
  OrganizationProvider,
  RequireOrganization,
} from '../modules/organization/ui/OrganizationGate'
import { OrganizationName } from '../modules/organization/ui/OrganizationName'
import { createQueryClient } from '../shared/api/queryClient'
import { Offline } from '../shared/ui/states'
import { ClearQueriesOnSignOut } from './ClearQueriesOnSignOut'
import { UpdatePrompt } from './pwa/UpdatePrompt'
import { WorkspaceFrame } from './workspace/WorkspaceLayout'
import { WorkspaceRoutes } from './workspace/WorkspaceRoutes'

type Props = {
  config: AppConfig | ConfigError
  healthApi: HealthApi
  authApi: AuthApi
  organizationApi: OrganizationApi
}

export function App({ config, healthApi, authApi, organizationApi }: Props) {
  // One in-memory server-state cache per app instance (never persisted).
  const [queryClient] = useState(createQueryClient)
  if (config instanceof Error) {
    return (
      <main className="shell">
        <div role="alert" className="config-error">
          <h1>Помилка конфігурації</h1>
          <p>Застосунок не може стартувати: некоректна конфігурація оточення.</p>
          <p className="config-error__detail">{config.message}</p>
        </div>
      </main>
    )
  }

  return (
    <QueryClientProvider client={queryClient}>
      <AuthProvider api={authApi}>
        <ClearQueriesOnSignOut client={queryClient} />
        <OrganizationProvider api={organizationApi}>
          <div className="shell">
            <header className="shell__header">
              <h1>Zapys</h1>
              {config.environment !== 'production' && (
                <span className="env-badge">{config.environment}</span>
              )}
              <OrganizationName />
              <UserMenu />
            </header>
            <main>
              <ConnectionIndicator api={healthApi} />
              <RequireAuth offline={offlineWorkspace}>
                <RequireOrganization offline={offlineWorkspace}>
                  <WorkspaceRoutes organizationApi={organizationApi} />
                </RequireOrganization>
              </RequireAuth>
            </main>
            <UpdatePrompt />
          </div>
        </OrganizationProvider>
      </AuthProvider>
    </QueryClientProvider>
  )
}

// Offline before the session or organization could be loaded: navigation
// keeps working and every section shows the offline state (workspace spec).
function offlineWorkspace(retry: () => void) {
  return (
    <WorkspaceFrame>
      <Offline onRetry={retry} />
    </WorkspaceFrame>
  )
}
