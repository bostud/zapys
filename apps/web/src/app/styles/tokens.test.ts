import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { cssVariables } from '../../shared/ui/palette'

const css = (name: string) => readFileSync(resolve(__dirname, name), 'utf8')

describe('tokens.css', () => {
  const tokens = css('tokens.css')

  it.each(Object.entries(cssVariables()))('defines %s from the palette', (name, value) => {
    expect(tokens).toMatch(new RegExp(`${name}:\\s*${value}\\s*;`, 'i'))
  })

  it('has no dark colour scheme (light theme only)', () => {
    for (const file of ['tokens.css', 'base.css', 'components.css', '../app.css']) {
      expect(css(file), file).not.toMatch(/prefers-color-scheme/)
    }
  })
})
