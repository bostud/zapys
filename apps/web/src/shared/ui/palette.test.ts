import { describe, expect, it } from 'vitest'
import {
  contrastRatio,
  darkEventColors,
  darkTheme,
  eventColors,
  type Palette,
  theme,
} from './palette'

// design-system: «Контраст тексту» (WCAG 2.2 AA: 4.5:1 for normal text).
const AA = 4.5

describe('contrastRatio', () => {
  it('matches the WCAG reference values', () => {
    expect(contrastRatio('#000000', '#FFFFFF')).toBeCloseTo(21, 1)
    expect(contrastRatio('#FFFFFF', '#FFFFFF')).toBeCloseTo(1, 5)
    expect(contrastRatio('#777777', '#FFFFFF')).toBeCloseTo(4.48, 1)
  })
})

const pairs = (t: Palette): [string, string, string][] => [
  ['text on page', t.text, t.bg],
  ['text on card', t.text, t.surface],
  ['muted on card', t.muted, t.surface],
  ['muted on page', t.muted, t.bg],
  ['label on primary button', t.onPrimary, t.primary],
  ['primary link on card', t.primary, t.surface],
  ['primary on its soft tint', t.primary, t.primarySoft],
  ['label on accent', t.onAccent, t.accent],
  ['label on danger button', t.onDanger, t.danger],
  ['danger text on card', t.danger, t.surface],
  ['success text on card', t.success, t.surface],
  ['cancelled record', t.cancelledText, t.cancelledBg],
]

describe.each([
  ['light', theme, eventColors],
  ['dark', darkTheme, darkEventColors],
] as const)('%s theme', (_, t, events) => {
  it.each(pairs(t))('%s is readable', (_, fg, bg) => {
    expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(AA)
  })

  // finance: the bars are told apart from the card (3:1 for graphics).
  it('has chart colors that stand out on a card', () => {
    expect(contrastRatio(t.income, t.surface)).toBeGreaterThanOrEqual(3)
    expect(contrastRatio(t.expense, t.surface)).toBeGreaterThanOrEqual(3)
  })

  it('has at least eight distinct record colors', () => {
    expect(events.length).toBeGreaterThanOrEqual(8)
    expect(new Set(events.map((c) => c.bg)).size).toBe(events.length)
  })

  it.each(events.map((c, i) => [i, c] as const))('record text on color %i is readable', (_, c) => {
    expect(contrastRatio(t.text, c.bg)).toBeGreaterThanOrEqual(AA)
  })
})

describe('dark theme', () => {
  it('has as many record colors as the light one, so a service keeps its slot', () => {
    expect(darkEventColors).toHaveLength(eventColors.length)
  })

  it.each([
    ['dark green', darkTheme.bgFrom],
    ['dark purple', darkTheme.bgTo],
  ])('text and muted text stay readable on the %s end of the page gradient', (_, end) => {
    expect(contrastRatio(darkTheme.text, end)).toBeGreaterThanOrEqual(AA)
    expect(contrastRatio(darkTheme.muted, end)).toBeGreaterThanOrEqual(AA)
  })

  it('has every role of the light palette', () => {
    expect(Object.keys(darkTheme)).toEqual(expect.arrayContaining(Object.keys(theme)))
  })
})
