import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, describe, expect, it } from 'vitest'
import { memoryStorage } from '../../test/media'
import { resolveTheme, THEME_COLOR, THEME_KEY, type ThemeChoice } from './theme'

// dark-theme design D2: the inline script in index.html sets the theme before
// the first paint and must agree with resolveTheme + applyTheme.
const html = readFileSync(resolve(__dirname, '../../../index.html'), 'utf8')
const script = /<script id="theme-init">([\s\S]*?)<\/script>/.exec(html)?.[1] ?? ''

function run(store: ReturnType<typeof memoryStorage>, dark: boolean) {
  document.head.innerHTML = '<meta name="theme-color" content="#000000">'
  const matchMedia = (q: string) => ({ matches: dark && q === '(prefers-color-scheme: dark)' })
  new Function('localStorage', 'matchMedia', 'document', script)(store, matchMedia, document)
  return {
    theme: document.documentElement.getAttribute('data-theme'),
    color: document.querySelector('meta[name="theme-color"]')!.getAttribute('content'),
  }
}

afterEach(() => {
  document.documentElement.removeAttribute('data-theme')
  document.head.innerHTML = ''
})

describe('index.html theme script', () => {
  const stores: [string, () => ReturnType<typeof memoryStorage>, ThemeChoice][] = [
    ['nothing stored', () => memoryStorage(), 'system'],
    ['light', () => memoryStorage({ [THEME_KEY]: 'light' }), 'light'],
    ['dark', () => memoryStorage({ [THEME_KEY]: 'dark' }), 'dark'],
    ['an unknown value', () => memoryStorage({ [THEME_KEY]: 'purple' }), 'system'],
    ['a storage that throws', () => memoryStorage({}, true), 'system'],
  ]

  describe.each([true, false])('on a device with dark scheme = %s', (dark) => {
    it.each(stores)('with %s it agrees with resolveTheme', (_, store, choice) => {
      const expected = resolveTheme(choice, dark)
      const out = run(store(), dark)
      expect(out.theme).toBe(expected)
      expect(out.color?.toLowerCase()).toBe(THEME_COLOR[expected].toLowerCase())
    })
  })

  it('runs before any stylesheet or module script', () => {
    const at = html.indexOf('<script id="theme-init">')
    expect(at).toBeGreaterThan(html.indexOf('<meta name="theme-color"'))
    for (const later of ['<link rel="stylesheet"', '<script type="module"', '<script src=']) {
      const i = html.indexOf(later)
      if (i >= 0) expect(at, later).toBeLessThan(i)
    }
  })
})
