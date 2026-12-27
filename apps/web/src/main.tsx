import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { App } from './app/App'
import './app/styles/fonts.css'
import './app/styles/tokens.css'
import './app/styles/base.css'
import './app/styles/components.css'
import './app/app.css'
import { ConfigError, loadConfig } from './config'
import { noopAnalytics } from './modules/analytics/application/ports'
import { createGtagAnalytics } from './modules/analytics/infrastructure/gtagAnalytics'
import { fetchAuthApi } from './modules/auth/infrastructure/fetchAuthApi'
import { fetchOrganizationApi } from './modules/organization/infrastructure/fetchOrganizationApi'
import { fetchHealthApi } from './modules/connection/infrastructure/fetchHealthApi'

function readConfig() {
  try {
    return loadConfig()
  } catch (err) {
    return err instanceof ConfigError ? err : new ConfigError(String(err))
  }
}

const config = readConfig()
// Google is loaded only with a valid measurement ID (usage-analytics spec).
const analytics =
  config instanceof Error || !config.gaMeasurementId
    ? noopAnalytics
    : createGtagAnalytics(config.gaMeasurementId)

const root = document.getElementById('root')
if (!root) throw new Error('#root element not found')

createRoot(root).render(
  <StrictMode>
    <BrowserRouter>
      <App
        config={config}
        healthApi={fetchHealthApi}
        authApi={fetchAuthApi}
        organizationApi={fetchOrganizationApi}
        analytics={analytics}
      />
    </BrowserRouter>
  </StrictMode>,
)
