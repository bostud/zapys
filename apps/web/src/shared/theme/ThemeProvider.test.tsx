import { act, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fakeColorScheme, memoryStorage } from '../../test/media'
import { THEME_KEY } from './theme'
import { ThemeProvider } from './ThemeProvider'
import { useTheme } from './themeContext'

function Probe() {
  const { choice, resolved, setChoice } = useTheme()
  return (
    <>
      <output data-testid="state">{`${choice}/${resolved}`}</output>
      <button onClick={() => setChoice('dark')}>dark</button>
      <button onClick={() => setChoice('system')}>system</button>
    </>
  )
}

const state = () => screen.getByTestId('state').textContent
const htmlTheme = () => document.documentElement.dataset.theme

afterEach(() => {
  vi.unstubAllGlobals()
  document.documentElement.removeAttribute('data-theme')
})

describe('ThemeProvider', () => {
  it('follows a dark device when nothing is stored', () => {
    fakeColorScheme(true)
    render(
      <ThemeProvider storage={memoryStorage()}>
        <Probe />
      </ThemeProvider>,
    )
    expect(state()).toBe('system/dark')
    expect(htmlTheme()).toBe('dark')
  })

  it('switches with the device scheme in «system», without remounting', () => {
    const device = fakeColorScheme(false)
    render(
      <ThemeProvider storage={memoryStorage()}>
        <Probe />
      </ThemeProvider>,
    )
    expect(htmlTheme()).toBe('light')
    act(() => device.setDark(true))
    expect(state()).toBe('system/dark')
    expect(htmlTheme()).toBe('dark')
  })

  it('keeps an explicit light theme when the device goes dark', () => {
    const device = fakeColorScheme(false)
    render(
      <ThemeProvider storage={memoryStorage({ [THEME_KEY]: 'light' })}>
        <Probe />
      </ThemeProvider>,
    )
    act(() => device.setDark(true))
    expect(state()).toBe('light/light')
    expect(htmlTheme()).toBe('light')
  })

  it('stores a choice and forgets it on «system»', () => {
    fakeColorScheme(false)
    const store = memoryStorage()
    render(
      <ThemeProvider storage={store}>
        <Probe />
      </ThemeProvider>,
    )
    act(() => screen.getByRole('button', { name: 'dark' }).click())
    expect(store.data.get(THEME_KEY)).toBe('dark')
    expect(htmlTheme()).toBe('dark')
    act(() => screen.getByRole('button', { name: 'system' }).click())
    expect(store.data.has(THEME_KEY)).toBe(false)
    expect(state()).toBe('system/light')
  })

  it('still switches when the storage refuses', () => {
    fakeColorScheme(false)
    render(
      <ThemeProvider storage={memoryStorage({}, true)}>
        <Probe />
      </ThemeProvider>,
    )
    act(() => screen.getByRole('button', { name: 'dark' }).click())
    expect(state()).toBe('dark/dark')
    expect(htmlTheme()).toBe('dark')
  })
})
