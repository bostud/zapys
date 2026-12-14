import { describe, expect, it } from 'vitest'
import { contrastRatio, eventColors, theme } from './palette'

// design-system: «Контраст тексту» (WCAG 2.2 AA: 4.5:1 for normal text).
const AA = 4.5

describe('contrastRatio', () => {
  it('matches the WCAG reference values', () => {
    expect(contrastRatio('#000000', '#FFFFFF')).toBeCloseTo(21, 1)
    expect(contrastRatio('#FFFFFF', '#FFFFFF')).toBeCloseTo(1, 5)
    expect(contrastRatio('#777777', '#FFFFFF')).toBeCloseTo(4.48, 1)
  })
})

describe('theme palette', () => {
  const pairs: [string, string, string][] = [
    ['text on page', theme.text, theme.bg],
    ['text on card', theme.text, theme.surface],
    ['muted on card', theme.muted, theme.surface],
    ['muted on page', theme.muted, theme.bg],
    ['label on primary button', theme.onPrimary, theme.primary],
    ['primary link on card', theme.primary, theme.surface],
    ['primary on its soft tint', theme.primary, theme.primarySoft],
    ['label on accent', theme.onAccent, theme.accent],
    ['label on danger button', theme.onDanger, theme.danger],
    ['danger text on card', theme.danger, theme.surface],
    ['success text on card', theme.success, theme.surface],
    ['cancelled record', theme.cancelledText, theme.cancelledBg],
  ]

  it.each(pairs)('%s is readable', (_, fg, bg) => {
    expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(AA)
  })
})

describe('calendar record colors', () => {
  it('has at least eight distinct colors', () => {
    expect(eventColors.length).toBeGreaterThanOrEqual(8)
    expect(new Set(eventColors.map((c) => c.bg)).size).toBe(eventColors.length)
  })

  it.each(eventColors.map((c, i) => [i, c] as const))(
    'record text on color %i is readable',
    (_, c) => {
      expect(contrastRatio(theme.text, c.bg)).toBeGreaterThanOrEqual(AA)
    },
  )
})
