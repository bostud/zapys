import { QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, Navigate, Route, Routes, useLocation } from 'react-router'
import type { AppConfig, ConfigError } from '../config'
import { type Analytics, noopAnalytics } from '../modules/analytics/application/ports'
import { AnalyticsProvider } from '../modules/analytics/ui/AnalyticsProvider'
import { ConsentBanner, CookiesLink } from '../modules/analytics/ui/ConsentBanner'
import { TrackPageViews } from '../modules/analytics/ui/TrackPageViews'
import type { AuthApi } from '../modules/auth/application/ports'
import { AuthProvider, RequireAuth, ServiceLanding } from '../modules/auth/ui/AuthGate'
import { SIGN_IN_PATH } from '../modules/auth/ui/authContext'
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
import { servicePath } from '../shared/routes'
import { ThemeProvider } from '../shared/theme/ThemeProvider'
import { Offline } from '../shared/ui/states'
import { ClearQueriesOnSignOut } from './ClearQueriesOnSignOut'
import { UpdatePrompt } from './pwa/UpdatePrompt'
import { WorkspaceFrame } from './workspace/WorkspaceLayout'
import { sections } from './workspace/sections'
import { WorkspaceRoutes } from './workspace/WorkspaceRoutes'
import { ThemeMenu } from './ThemeMenu'

type Props = {
  config: AppConfig | ConfigError
  healthApi: HealthApi
  authApi: AuthApi
  organizationApi: OrganizationApi
  /** Off (noop) unless a measurement ID is configured (usage-analytics spec). */
  analytics?: Analytics
}

export function App({
  config,
  healthApi,
  authApi,
  organizationApi,
  analytics = noopAnalytics,
}: Props) {
  // One in-memory server-state cache per app instance (never persisted).
  const [queryClient] = useState(createQueryClient)
  // The theme belongs to the browser, not the session (theme-preference spec).
  return (
    <ThemeProvider>
      <AnalyticsProvider analytics={analytics}>
        <Portal
          config={config}
          healthApi={healthApi}
          authApi={authApi}
          organizationApi={organizationApi}
          queryClient={queryClient}
        />
      </AnalyticsProvider>
    </ThemeProvider>
  )
}

function Portal({
  config,
  healthApi,
  authApi,
  organizationApi,
  queryClient,
}: Props & { queryClient: ReturnType<typeof createQueryClient> }) {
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
            <TrackPageViews />
            <header className="shell__header">
              <h1>
                {/* The service page opens beside the work, which stays where it is. */}
                <a
                  className="brand"
                  href="/"
                  target="_blank"
                  rel="noopener"
                  title="Відкриється в новій вкладці"
                >
                  Zapys
                </a>
              </h1>
              {config.environment !== 'production' && (
                <span className="env-badge">{config.environment}</span>
              )}
              <OrganizationName />
              <ThemeMenu />
              <UserMenu />
            </header>
            <main>
              <ConnectionIndicator api={healthApi} />
              <Routes>
                <Route index element={<ServiceLanding />} />
                {/* Signs a guest in, or sends a signed-in user on to returnTo. */}
                <Route path={SIGN_IN_PATH} element={<RequireAuth>{null}</RequireAuth>} />
                <Route
                  path="/service/*"
                  element={
                    <RequireAuth offline={offlineWorkspace}>
                      <RequireOrganization offline={offlineWorkspace}>
                        <WorkspaceRoutes organizationApi={organizationApi} />
                      </RequireOrganization>
                    </RequireAuth>
                  }
                />
                {formerSectionPaths.map((path) => (
                  <Route key={path} path={`${path}/*`} element={<FormerAddress />} />
                ))}
                <Route path="*" element={<PortalNotFound />} />
              </Routes>
            </main>
            <CookiesLink />
            <ConsentBanner />
            <UpdatePrompt />
          </div>
        </OrganizationProvider>
      </AuthProvider>
    </QueryClientProvider>
  )
}

// Sections lived at the portal root before the workspace moved under /service.
const formerSectionPaths = [...sections.map((s) => s.path), '/settings']

/** Keeps bookmarks and installed apps from before the move working. */
function FormerAddress() {
  const { pathname, search, hash } = useLocation()
  return <Navigate to={servicePath(pathname) + search + hash} replace />
}

function PortalNotFound() {
  return (
    <section className="section">
      <h2>Сторінку не знайдено</h2>
      <Link to="/">На головну</Link>
    </section>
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
