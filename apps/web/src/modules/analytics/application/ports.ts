// The analytics port (usage-analytics spec). Google is one adapter behind it;
// without a measurement ID the portal runs with noopAnalytics.

/**
 * Key events. They carry no parameters by design: nothing a user typed or a
 * record's ID can reach analytics («Без персональних і бізнес-даних»).
 */
export type AnalyticsEvent =
  | 'login'
  | 'organization_created'
  | 'record_created'
  | 'sale_created'
  | 'person_created'
  | 'service_created'
  | 'storage_item_created'

export type ConsentChoice = 'granted' | 'denied'

export interface Analytics {
  /** False when analytics is off: no banner, nothing is sent. */
  readonly enabled: boolean
  /** A page view for an already normalized path (see normalizePath). */
  pageView(path: string): void
  event(name: AnalyticsEvent): void
  /** The choice kept in this browser, or null if the user has not chosen. */
  consent(): ConsentChoice | null
  setConsent(choice: ConsentChoice): void
}

export const noopAnalytics: Analytics = {
  enabled: false,
  pageView() {},
  event() {},
  consent: () => null,
  setConsent() {},
}
