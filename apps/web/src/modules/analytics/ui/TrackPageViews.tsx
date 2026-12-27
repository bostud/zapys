import { useEffect, useRef } from 'react'
import { useLocation } from 'react-router'
import { normalizePath } from '../domain/normalizePath'
import { useAnalytics } from './analyticsContext'

/**
 * One page view per path the user opens (usage-analytics spec «Перегляди
 * сторінок за маршрутами»). A change of the query or hash alone is not a page.
 */
export function TrackPageViews() {
  const analytics = useAnalytics()
  const { pathname } = useLocation()
  // StrictMode runs effects twice; the ref survives, so the view is sent once.
  const sent = useRef<string | null>(null)

  useEffect(() => {
    if (sent.current === pathname) return
    sent.current = pathname
    analytics.pageView(normalizePath(pathname))
  }, [analytics, pathname])

  return null
}
