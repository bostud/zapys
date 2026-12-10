import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app/App'
import './app/app.css'
import { ConfigError, loadConfig } from './config'
import { fetchHealthApi } from './modules/connection/infrastructure/fetchHealthApi'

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
    <App config={readConfig()} healthApi={fetchHealthApi} />
  </StrictMode>,
)
