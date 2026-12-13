/** "2026-03-21" (or an RFC 3339 time with the organization's offset) → "21.03.2026". */
export function formatDate(isoDate: string): string {
  const [y, m, d] = isoDate.slice(0, 10).split('-')
  return `${d}.${m}.${y}`
}
