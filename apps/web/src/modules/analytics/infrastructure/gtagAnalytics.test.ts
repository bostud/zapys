import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CONSENT_KEY, createGtagAnalytics } from './gtagAnalytics'

const ID = 'G-ABC123XYZ'

/** dataLayer holds Arguments objects; compare them as arrays. */
const calls = () => (window.dataLayer ?? []).map((a) => Array.from(a as ArrayLike<unknown>))
const scripts = () => document.querySelectorAll('script[src*="googletagmanager.com/gtag/js"]')

function clearCookies() {
  for (const c of document.cookie.split(';')) {
    const name = c.split('=', 1)[0]?.trim()
    if (name) document.cookie = `${name}=; Max-Age=0; path=/`
  }
}

beforeEach(() => {
  delete window.dataLayer
  delete window.gtag
  document.head.innerHTML = ''
  localStorage.clear()
  clearCookies()
})
afterEach(() => vi.restoreAllMocks())

describe('createGtagAnalytics', () => {
  it('denies all storage before anything else when nothing was chosen', () => {
    createGtagAnalytics(ID)
    expect(calls()[0]).toEqual([
      'consent',
      'default',
      {
        analytics_storage: 'denied',
        ad_storage: 'denied',
        ad_user_data: 'denied',
        ad_personalization: 'denied',
      },
    ])
  })

  it('grants analytics storage by default when the user accepted earlier', () => {
    localStorage.setItem(CONSENT_KEY, 'granted')
    const analytics = createGtagAnalytics(ID)
    expect(calls()[0]?.[2]).toMatchObject({ analytics_storage: 'granted', ad_storage: 'denied' })
    expect(analytics.consent()).toBe('granted')
  })

  it('configures the stream without automatic page views, signals or ads', () => {
    createGtagAnalytics(ID)
    expect(calls()).toContainEqual([
      'config',
      ID,
      {
        send_page_view: false,
        allow_google_signals: false,
        allow_ad_personalization_signals: false,
      },
    ])
  })

  it('loads the Google tag once, asynchronously, even when created twice', () => {
    createGtagAnalytics(ID)
    const before = calls().length
    createGtagAnalytics(ID)

    expect(scripts()).toHaveLength(1)
    const script = scripts()[0] as HTMLScriptElement
    expect(script.async).toBe(true)
    expect(script.src).toBe(`https://www.googletagmanager.com/gtag/js?id=${ID}`)
    expect(calls()).toHaveLength(before)
  })

  it('sends a page view with the given path as the page location for later hits too', () => {
    const analytics = createGtagAnalytics(ID)
    analytics.pageView('/service/people/:id')

    const loc = `${window.location.origin}/service/people/:id`
    expect(calls().slice(-2)).toEqual([
      ['set', { page_location: loc }],
      ['event', 'page_view', { page_location: loc }],
    ])
  })

  it('sends an event with no parameters', () => {
    createGtagAnalytics(ID).event('sale_created')
    expect(calls().at(-1)).toEqual(['event', 'sale_created'])
  })

  it('keeps an accepted choice and grants analytics storage', () => {
    const analytics = createGtagAnalytics(ID)
    analytics.setConsent('granted')

    expect(localStorage.getItem(CONSENT_KEY)).toBe('granted')
    expect(analytics.consent()).toBe('granted')
    expect(calls().at(-1)).toEqual(['consent', 'update', { analytics_storage: 'granted' }])
  })

  it('on withdrawal denies storage and deletes the _ga cookies', () => {
    document.cookie = '_ga=GA1.1.123.456; path=/'
    document.cookie = '_ga_ABC123XYZ=GS1.1.789; path=/'
    document.cookie = 'other=keep; path=/'
    const analytics = createGtagAnalytics(ID)

    analytics.setConsent('denied')

    expect(localStorage.getItem(CONSENT_KEY)).toBe('denied')
    expect(calls().at(-1)).toEqual(['consent', 'update', { analytics_storage: 'denied' }])
    expect(document.cookie).not.toMatch(/_ga/)
    expect(document.cookie).toContain('other=keep')
  })

  it('stays quiet when the tag fails to load', () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    createGtagAnalytics(ID)

    expect(() => scripts()[0]?.dispatchEvent(new Event('error'))).not.toThrow()
    expect(error).not.toHaveBeenCalled()
  })

  it('treats unavailable storage as no choice, and never throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })

    const analytics = createGtagAnalytics(ID)
    expect(analytics.consent()).toBeNull()
    expect(calls()[0]?.[2]).toMatchObject({ analytics_storage: 'denied' })
    expect(() => analytics.setConsent('granted')).not.toThrow()
    expect(analytics.consent()).toBe('granted')
  })
})
