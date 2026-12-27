// The only module that reads runtime configuration (ADR-0004). Values come from
// /config.js, generated from WEB_* env vars when the web container starts, so
// one image serves every environment. Never put secrets there.

const ENVIRONMENTS = ['development', 'staging', 'production'] as const

// A GA4 measurement ID; anything else (Universal Analytics, typos) is refused.
const GA_MEASUREMENT_ID = /^G-[A-Z0-9]+$/

export type AppConfig = {
  environment: (typeof ENVIRONMENTS)[number]
  /** Google Analytics is on only when set (usage-analytics spec). */
  gaMeasurementId: string | null
}

export class ConfigError extends Error {
  override name = 'ConfigError'
}

declare global {
  interface Window {
    __APP_CONFIG__?: unknown
  }
}

export function parseConfig(raw: unknown): AppConfig {
  if (typeof raw !== 'object' || raw === null) {
    throw new ConfigError('runtime config (/config.js) is missing or not an object')
  }
  const { environment, gaMeasurementId } = raw as Record<string, unknown>
  if (!ENVIRONMENTS.includes(environment as AppConfig['environment'])) {
    throw new ConfigError(`environment must be one of ${ENVIRONMENTS.join(', ')}`)
  }
  return {
    environment: environment as AppConfig['environment'],
    gaMeasurementId: parseMeasurementId(gaMeasurementId),
  }
}

function parseMeasurementId(raw: unknown): string | null {
  if (raw === undefined || raw === null || raw === '') return null
  if (typeof raw !== 'string' || !GA_MEASUREMENT_ID.test(raw)) {
    throw new ConfigError('gaMeasurementId must be a GA4 measurement ID like G-XXXXXXX')
  }
  return raw
}

export function loadConfig(): AppConfig {
  return parseConfig(window.__APP_CONFIG__)
}
