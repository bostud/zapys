import { describe, expect, expectTypeOf, it } from 'vitest'
import { type Analytics, noopAnalytics } from './ports'

describe('noopAnalytics (analytics off)', () => {
  it('sends nothing and loads no Google tag', () => {
    noopAnalytics.pageView('/service/people')
    noopAnalytics.event('sale_created')
    noopAnalytics.setConsent('granted')

    expect(noopAnalytics.enabled).toBe(false)
    expect(noopAnalytics.consent()).toBeNull()
    expect(window.dataLayer).toBeUndefined()
    expect(document.querySelector('script')).toBeNull()
  })

  it('takes no event parameters, so no personal data can be passed', () => {
    expectTypeOf<Analytics['event']>().parameters.toEqualTypeOf<
      [
        | 'login'
        | 'organization_created'
        | 'record_created'
        | 'sale_created'
        | 'person_created'
        | 'service_created'
        | 'storage_item_created',
      ]
    >()
    // @ts-expect-error: events have no parameters (usage-analytics spec)
    noopAnalytics.event('person_created', { name: 'Олена Коваль' })
  })
})
