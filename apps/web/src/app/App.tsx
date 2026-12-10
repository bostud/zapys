import type { AppConfig, ConfigError } from '../config'
import type { HealthApi } from '../modules/connection/application/ports'
import { ConnectionIndicator } from '../modules/connection/ui/ConnectionIndicator'
import { UpdatePrompt } from './pwa/UpdatePrompt'

type Props = {
  config: AppConfig | ConfigError
  healthApi: HealthApi
}

export function App({ config, healthApi }: Props) {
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
    <main className="shell">
      <header className="shell__header">
        <h1>Zapys</h1>
        {config.environment !== 'production' && (
          <span className="env-badge">{config.environment}</span>
        )}
      </header>
      <ConnectionIndicator api={healthApi} />
      <UpdatePrompt />
    </main>
  )
}
