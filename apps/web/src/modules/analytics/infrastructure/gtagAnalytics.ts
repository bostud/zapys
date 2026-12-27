// Google Analytics 4 through the Google tag (gtag.js): the only code that knows
// about window.gtag, dataLayer and the _ga cookies (portal-analytics design §3).
import type { Analytics, ConsentChoice } from '../application/ports'

declare global {
  interface Window {
    dataLayer?: unknown[]
    gtag?: (...args: unknown[]) => void
  }
}

export const CONSENT_KEY = 'zapys.analytics-consent'
const SCRIPT_ID = 'ga-gtag'

export function createGtagAnalytics(measurementId: string): Analytics {
  const gtag = install()
  let choice = readConsent()

  if (!document.getElementById(SCRIPT_ID)) {
    // Consent comes first, before the tag can read or write any cookie.
    gtag('consent', 'default', {
      analytics_storage: choice === 'granted' ? 'granted' : 'denied',
      ad_storage: 'denied',
      ad_user_data: 'denied',
      ad_personalization: 'denied',
    })
    gtag('js', new Date())
    // Page views are sent per route by the portal itself, with a normalized path.
    gtag('config', measurementId, {
      send_page_view: false,
      allow_google_signals: false,
      allow_ad_personalization_signals: false,
    })
    loadScript(measurementId)
  }

  return {
    enabled: true,
    pageView(path) {
      // Every later hit, events included, carries this location and not the
      // browser's own URL with its query string.
      const pageLocation = window.location.origin + path
      gtag('set', { page_location: pageLocation })
      gtag('event', 'page_view', { page_location: pageLocation })
    },
    event(name) {
      gtag('event', name)
    },
    consent: () => choice,
    setConsent(next: ConsentChoice) {
      choice = next
      writeConsent(next)
      gtag('consent', 'update', { analytics_storage: next })
      if (next === 'denied') deleteGaCookies()
    },
  }
}

function install(): (...args: unknown[]) => void {
  const dataLayer = (window.dataLayer ??= [])
  // gtag.js reads Arguments objects from dataLayer, not arrays.
  window.gtag ??= function gtag() {
    // eslint-disable-next-line prefer-rest-params
    dataLayer.push(arguments)
  }
  return window.gtag
}

function loadScript(measurementId: string) {
  const script = document.createElement('script')
  script.id = SCRIPT_ID
  script.async = true
  script.src = `https://www.googletagmanager.com/gtag/js?id=${encodeURIComponent(measurementId)}`
  // Blocked or offline: the portal works on, and calls stay queued in dataLayer.
  script.onerror = () => {}
  document.head.appendChild(script)
}

function readConsent(): ConsentChoice | null {
  try {
    const value = localStorage.getItem(CONSENT_KEY)
    return value === 'granted' || value === 'denied' ? value : null
  } catch {
    return null
  }
}

function writeConsent(choice: ConsentChoice) {
  try {
    localStorage.setItem(CONSENT_KEY, choice)
  } catch {
    // Storage unavailable: the choice holds for this page only.
  }
}

/**
 * Removes _ga and _ga_<stream> cookies. GA sets them on the widest domain it
 * can, so try the host and every parent domain, and host-only too.
 */
function deleteGaCookies() {
  const names = document.cookie
    .split(';')
    .map((c) => c.split('=', 1)[0]?.trim() ?? '')
    .filter((name) => name === '_ga' || name.startsWith('_ga_'))
  const labels = window.location.hostname.split('.')
  const domains = labels.slice(0, -1).map((_, i) => labels.slice(i).join('.'))
  for (const name of names) {
    document.cookie = `${name}=; Max-Age=0; path=/`
    for (const domain of domains) {
      document.cookie = `${name}=; Max-Age=0; path=/; domain=.${domain}`
    }
  }
}
