import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { cssVariables, darkEventColors, darkTheme } from '../../shared/ui/palette'

const css = (name: string) => readFileSync(resolve(__dirname, name), 'utf8')

/** The declarations of the first rule with exactly this selector. */
function block(source: string, selector: string): string {
  const start = source.indexOf(`${selector} {`)
  if (start < 0) return ''
  return source.slice(start, source.indexOf('}', start))
}

describe('tokens.css', () => {
  const tokens = css('tokens.css')
  const light = block(tokens, ':root')
  const dark = block(tokens, ":root[data-theme='dark']")

  it.each(Object.entries(cssVariables()))(
    'defines %s from the light palette in :root',
    (name, value) => {
      expect(light).toMatch(new RegExp(`${name}:\\s*${value}\\s*;`, 'i'))
    },
  )

  it.each(Object.entries(cssVariables(darkTheme, darkEventColors)))(
    'defines %s from the dark palette under data-theme=dark',
    (name, value) => {
      expect(dark).toMatch(new RegExp(`${name}:\\s*${value}\\s*;`, 'i'))
    },
  )

  it('sets the page and card backgrounds and the native colour scheme for each theme', () => {
    for (const [theme, rules] of [
      ['light', light],
      ['dark', dark],
    ]) {
      expect(rules, theme).toMatch(/--page-bg:/)
      expect(rules, theme).toMatch(/--card-bg:/)
      expect(rules, theme).toMatch(new RegExp(`color-scheme:\\s*${theme}\\s*;`))
    }
    expect(dark).toMatch(
      /--page-bg:\s*linear-gradient\(135deg,\s*var\(--color-bg-from\),\s*var\(--color-bg-to\)\)/,
    )
  })

  it('follows the device scheme only through data-theme, set by script (dark-theme design D1)', () => {
    for (const file of ['tokens.css', 'base.css', 'components.css', '../app.css']) {
      expect(css(file), file).not.toMatch(/prefers-color-scheme/)
    }
  })
})
