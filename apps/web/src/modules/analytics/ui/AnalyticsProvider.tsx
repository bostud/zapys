import { type ReactNode, useCallback, useMemo, useState } from 'react'
import type { Analytics, ConsentChoice } from '../application/ports'
import { AnalyticsContext } from './analyticsContext'

type Props = { analytics: Analytics; children: ReactNode }

/**
 * Analytics for the whole portal (usage-analytics spec): the port for page
 * views and events, and the consent choice with its banner.
 */
export function AnalyticsProvider({ analytics, children }: Props) {
  const [choice, setChoice] = useState<ConsentChoice | null>(() => analytics.consent())
  const [reopened, setReopened] = useState(false)

  const choose = useCallback(
    (next: ConsentChoice) => {
      analytics.setConsent(next)
      setChoice(next)
      setReopened(false)
    },
    [analytics],
  )
  const openBanner = useCallback(() => setReopened(true), [])

  const value = useMemo(
    () => ({
      analytics,
      choice,
      choose,
      bannerOpen: analytics.enabled && (choice === null || reopened),
      openBanner,
    }),
    [analytics, choice, choose, reopened, openBanner],
  )
  return <AnalyticsContext.Provider value={value}>{children}</AnalyticsContext.Provider>
}
