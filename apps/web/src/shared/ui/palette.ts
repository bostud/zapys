// Single source of the app's colours, light and dark (design-system spec).
// tokens.css mirrors these values as CSS variables; a test keeps the two in step.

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
  // Bars of the finance histogram; the pair is told apart by colour-blind people too.
  income: '#0E8A6E',
  expense: '#D9661A',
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

/**
 * The dark theme (dark-theme design D5): the page is a gradient from dark
 * green (bgFrom) to dark purple (bgTo); bg is the solid colour behind
 * calendar cells and other fills.
 */
export const darkTheme = {
  bg: '#141827',
  bgFrom: '#0B1F1C',
  bgTo: '#1A1030',
  surface: '#1E1830',
  border: '#342C4A',
  text: '#ECEAF4',
  muted: '#A9A3BF',
  primary: '#3DBEA2',
  primarySoft: '#173B36',
  onPrimary: '#0B1F1C',
  accent: '#F5A524',
  onAccent: '#1F2933',
  danger: '#F97066',
  onDanger: '#2A0E0B',
  success: '#4ADE80',
  cancelledBg: '#2C2840',
  cancelledText: '#B7B1C9',
  income: '#2FA58B',
  expense: '#D97A34',
} as const

/** Dark calendar record colours: a dark fill and a bright edge of the same hue. */
export const darkEventColors = [
  { bg: '#123A2E', edge: '#3FBF8A' },
  { bg: '#16304F', edge: '#5B9BF0' },
  { bg: '#2A2150', edge: '#9D85F2' },
  { bg: '#3D2716', edge: '#F0954D' },
  { bg: '#3F1C2A', edge: '#EC6A8F' },
  { bg: '#3A3112', edge: '#E0B93A' },
  { bg: '#11393B', edge: '#3CC3C8' },
  { bg: '#26361A', edge: '#93C452' },
] as const

export type Palette = Record<keyof typeof theme, string>
type EventColors = readonly { bg: string; edge: string }[]

/** CSS custom properties generated from a palette, as written in tokens.css. */
export function cssVariables(
  palette: Partial<Palette> & Record<string, string> = theme,
  events: EventColors = eventColors,
): Record<string, string> {
  const vars: Record<string, string> = {}
  for (const [key, value] of Object.entries(palette)) vars[`--color-${kebab(key)}`] = value
  events.forEach((c, i) => {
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
