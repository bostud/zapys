import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import {
  containing,
  dateParam,
  next,
  ofDate,
  parsePeriodKind,
  periodLabel,
  previous,
  type Period,
} from './period'

type Bounds = { from: string; to: string; label?: string }
type FixtureCase = Bounds & {
  name: string
  tz: string
  kind: string
  date?: string
  instant?: string
  hours?: number
  label: string
  previous?: Bounds
  next?: Bounds
}

// Shared with the API's Go tests (repo root testdata/); vitest runs in apps/web.
const fixture = JSON.parse(
  readFileSync(resolve(process.cwd(), '../../testdata/periods.json'), 'utf8'),
) as { cases: FixtureCase[] }

function expectBounds(p: Period, b: Bounds) {
  expect(p.from.getTime()).toBe(Date.parse(b.from))
  expect(p.to.getTime()).toBe(Date.parse(b.to))
  if (b.label) expect(periodLabel(p)).toBe(b.label)
}

describe('reporting periods (shared fixture)', () => {
  it('has cases', () => expect(fixture.cases.length).toBeGreaterThan(0))

  it.each(fixture.cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
    const kind = parsePeriodKind(c.kind)
    expect(kind).not.toBeNull()
    const p = c.date ? ofDate(kind!, c.date, c.tz) : containing(kind!, new Date(c.instant!), c.tz)

    expect(p.kind).toBe(c.kind)
    expectBounds(p, c)
    if (c.hours) expect((p.to.getTime() - p.from.getTime()) / 3_600_000).toBe(c.hours)
    if (c.previous) expectBounds(previous(p), c.previous)
    if (c.next) expectBounds(next(p), c.next)
  })
})

describe('dateParam', () => {
  it('is the first day of the period in the organization zone', () => {
    expect(dateParam(ofDate('week', '2026-03-29', 'Europe/Kyiv'))).toBe('2026-03-23')
    expect(dateParam(containing('day', new Date('2026-05-01T02:00:00Z'), 'America/New_York'))).toBe(
      '2026-04-30',
    )
  })
})

describe('parsePeriodKind', () => {
  it('rejects unknown kinds', () => {
    expect(parsePeriodKind('decade')).toBeNull()
    expect(parsePeriodKind(null)).toBeNull()
  })
})

describe('ofDate', () => {
  it('rejects malformed dates', () => {
    expect(() => ofDate('day', '2026-02-30', 'Europe/Kyiv')).toThrow()
    expect(() => ofDate('day', '29.03.2026', 'Europe/Kyiv')).toThrow()
  })
})
