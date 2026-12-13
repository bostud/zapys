/** The browser's IANA time zone (the onboarding default). */
export function browserTimezone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'Europe/Kyiv'
}

/** IANA zones the browser knows, always including the given ones. */
export function timezoneOptions(...include: string[]): string[] {
  const zones = new Set(Intl.supportedValuesOf('timeZone'))
  for (const z of include) if (z) zones.add(z)
  return [...zones].sort()
}
