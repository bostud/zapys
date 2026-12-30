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
import { fetchAuthApi } from './modules/auth/infrastructure/fetchAuthApi'
import { fetchOrganizationApi } from './modules/organization/infrastructure/fetchOrganizationApi'
import { fetchHealthApi } from './modules/connection/infrastructure/fetchHealthApi'
import { fetchStatsApi } from './modules/stats/infrastructure/fetchStatsApi'

function readConfig() {
  try {
    return loadConfig()
  } catch (err) {
    return err instanceof ConfigError ? err : new ConfigError(String(err))
  }
}

const root = document.getElementById('root')
if (!root) throw new Error('#root element not found')

createRoot(root).render(
  <StrictMode>
    <BrowserRouter>
      <App
        config={readConfig()}
        healthApi={fetchHealthApi}
        authApi={fetchAuthApi}
        organizationApi={fetchOrganizationApi}
        statsApi={fetchStatsApi}
      />
    </BrowserRouter>
  </StrictMode>,
)
