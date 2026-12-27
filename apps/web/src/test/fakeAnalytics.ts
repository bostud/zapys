// A recording Analytics for tests (not shipped: imported only by *.test.tsx).
import { vi } from 'vitest'
import type { Analytics, ConsentChoice } from '../modules/analytics/application/ports'

export function fakeAnalytics(choice: ConsentChoice | null = null) {
  let current = choice
  return {
    enabled: true,
    pageView: vi.fn<(path: string) => void>(),
    event: vi.fn<Analytics['event']>(),
    consent: () => current,
    setConsent: vi.fn((next: ConsentChoice) => {
      current = next
    }),
  } satisfies Analytics
}
