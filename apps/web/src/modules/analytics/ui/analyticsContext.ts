import { createContext, useContext } from 'react'
import { type Analytics, type ConsentChoice, noopAnalytics } from '../application/ports'

export type AnalyticsState = {
  analytics: Analytics
  /** The user's choice, or null until they make one. */
  choice: ConsentChoice | null
  choose: (choice: ConsentChoice) => void
  /** The consent banner is on screen. */
  bannerOpen: boolean
  /** Shows the banner again so the user can change their choice. */
  openBanner: () => void
}

export const AnalyticsContext = createContext<AnalyticsState | null>(null)

/** The analytics port; analytics is off (noop) outside AnalyticsProvider. */
export function useAnalytics(): Analytics {
  return useContext(AnalyticsContext)?.analytics ?? noopAnalytics
}

/** Consent state, or null when analytics is off. */
export function useConsent(): AnalyticsState | null {
  const state = useContext(AnalyticsContext)
  return state?.analytics.enabled ? state : null
}
