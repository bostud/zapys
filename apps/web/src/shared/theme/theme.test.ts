import { afterEach, describe, expect, it } from 'vitest'
import { memoryStorage } from '../../test/media'
import { darkTheme, theme } from '../ui/palette'
import { applyTheme, readChoice, resolveTheme, THEME_KEY, writeChoice } from './theme'

describe('readChoice', () => {
  it.each(['light', 'dark'] as const)('reads a stored «%s»', (v) => {
    expect(readChoice(memoryStorage({ [THEME_KEY]: v }))).toBe(v)
  })

  it.each([
    ['nothing stored', memoryStorage()],
    ['an unknown value', memoryStorage({ [THEME_KEY]: 'purple' })],
    ['a stored «system»', memoryStorage({ [THEME_KEY]: 'system' })],
    ['a storage that throws', memoryStorage({}, true)],
    ['no storage at all', undefined],
  ])('is «system» for %s', (_, store) => {
    expect(readChoice(store)).toBe('system')
  })
})

describe('writeChoice', () => {
  it('stores light and dark under zapys.theme', () => {
    const store = memoryStorage()
    writeChoice(store, 'dark')
    expect(store.data.get('zapys.theme')).toBe('dark')
    writeChoice(store, 'light')
    expect(store.data.get('zapys.theme')).toBe('light')
  })

  it('stores «system» as no choice', () => {
    const store = memoryStorage({ [THEME_KEY]: 'dark' })
    writeChoice(store, 'system')
    expect(store.data.has(THEME_KEY)).toBe(false)
  })

  it('swallows a storage that refuses to write', () => {
    expect(() => writeChoice(memoryStorage({}, true), 'dark')).not.toThrow()
    expect(() => writeChoice(undefined, 'dark')).not.toThrow()
  })
})

describe('resolveTheme', () => {
  it('an explicit choice wins over the device scheme', () => {
    expect(resolveTheme('light', true)).toBe('light')
    expect(resolveTheme('dark', false)).toBe('dark')
  })

  it('«system» follows the device scheme', () => {
    expect(resolveTheme('system', true)).toBe('dark')
    expect(resolveTheme('system', false)).toBe('light')
  })
})

describe('applyTheme', () => {
  afterEach(() => {
    document.documentElement.removeAttribute('data-theme')
    document.head.innerHTML = ''
  })

  it('sets data-theme on <html> and the browser bar colour', () => {
    document.head.innerHTML = '<meta name="theme-color" content="#000000">'
    const meta = document.querySelector('meta[name="theme-color"]')!
    applyTheme('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(meta.getAttribute('content')?.toLowerCase()).toBe(darkTheme.bgFrom.toLowerCase())
    applyTheme('light')
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(meta.getAttribute('content')?.toLowerCase()).toBe(theme.primary.toLowerCase())
  })

  it('works without a theme-color tag', () => {
    expect(() => applyTheme('dark')).not.toThrow()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })
})
