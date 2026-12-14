// Single source of the app's colours (design-system spec). tokens.css mirrors
// these values as CSS variables; a test keeps the two in step.

export const theme = {
  bg: '#F3F4F6',
  surface: '#FFFFFF',
  border: '#E3E6EA',
  text: '#1F2933',
  muted: '#5F6B7A',
  primary: '#0E5A52',
  primarySoft: '#E2F1EE',
  onPrimary: '#FFFFFF',
  accent: '#F5A524',
  onAccent: '#1F2933',
  danger: '#B42318',
  onDanger: '#FFFFFF',
  success: '#166534',
  cancelledBg: '#E5E7EB',
  cancelledText: '#4B5563',
} as const

/** Calendar record colours: a light fill for the block and a strong edge. */
export const eventColors = [
  { bg: '#D3F0E4', edge: '#2F9E6E' },
  { bg: '#D6E6FB', edge: '#3B7DDD' },
  { bg: '#E6DEFB', edge: '#7C5CE0' },
  { bg: '#FDE2CC', edge: '#E07A2C' },
  { bg: '#FAD7E0', edge: '#D9466F' },
  { bg: '#F8EDBE', edge: '#C49A16' },
  { bg: '#CDEEF0', edge: '#1A9CA1' },
  { bg: '#E2F1CA', edge: '#6E9F2A' },
] as const

/** CSS custom properties generated from the palette, as written in tokens.css. */
export function cssVariables(): Record<string, string> {
  const vars: Record<string, string> = {}
  for (const [key, value] of Object.entries(theme)) vars[`--color-${kebab(key)}`] = value
  eventColors.forEach((c, i) => {
    vars[`--event-${i}-bg`] = c.bg
    vars[`--event-${i}-edge`] = c.edge
  })
  return vars
}

function kebab(s: string): string {
  return s.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)
}

/** WCAG 2.x contrast ratio of two #RRGGBB colours. */
export function contrastRatio(a: string, b: string): number {
  const la = luminance(a)
  const lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

function luminance(hex: string): number {
  const channel = (i: number) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5)
}
