import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../shared/theme/ThemeProvider'
import { fakeColorScheme, memoryStorage } from '../test/media'
import { ThemeMenu } from './ThemeMenu'

function open(stored: Record<string, string> = {}) {
  fakeColorScheme(false)
  const store = memoryStorage(stored)
  render(
    <>
      <ThemeProvider storage={store}>
        <ThemeMenu />
      </ThemeProvider>
      <p>Поза меню</p>
    </>,
  )
  return store
}

const button = () => screen.getByRole('button', { name: 'Тема' })
const items = () => screen.getAllByRole('menuitemradio')
const checked = () => screen.getByRole('menuitemradio', { checked: true })
const htmlTheme = () => document.documentElement.dataset.theme

afterEach(() => {
  vi.unstubAllGlobals()
  document.documentElement.removeAttribute('data-theme')
})

describe('ThemeMenu', () => {
  it('opens a menu of three themes with «Як у системі» checked and focused', async () => {
    open()
    expect(button()).toHaveAttribute('aria-haspopup', 'menu')
    expect(button()).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()

    await userEvent.click(button())
    expect(button()).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('menu', { name: 'Тема' })).toBeInTheDocument()
    expect(items().map((i) => i.textContent)).toEqual(['Світла', 'Темна', 'Як у системі'])
    expect(checked()).toHaveTextContent('Як у системі')
    expect(checked()).toHaveFocus()
  })

  it('«Темна» switches at once, closes the menu and is checked next time', async () => {
    const store = open()
    await userEvent.click(button())
    await userEvent.click(screen.getByRole('menuitemradio', { name: 'Темна' }))

    expect(htmlTheme()).toBe('dark')
    expect(store.data.get('zapys.theme')).toBe('dark')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(button()).toHaveFocus()

    await userEvent.click(button())
    expect(checked()).toHaveTextContent('Темна')
  })

  it('shows the stored choice', async () => {
    open({ 'zapys.theme': 'light' })
    await userEvent.click(button())
    expect(checked()).toHaveTextContent('Світла')
  })

  it('moves with the arrow keys and picks with Enter', async () => {
    open()
    await userEvent.click(button())
    await userEvent.keyboard('{ArrowUp}')
    expect(screen.getByRole('menuitemradio', { name: 'Темна' })).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}{ArrowDown}')
    expect(screen.getByRole('menuitemradio', { name: 'Світла' })).toHaveFocus()
    await userEvent.keyboard('{End}')
    expect(screen.getByRole('menuitemradio', { name: 'Як у системі' })).toHaveFocus()
    await userEvent.keyboard('{Home}{ArrowDown}{Enter}')
    expect(htmlTheme()).toBe('dark')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it('Escape closes without a change and returns focus to the button', async () => {
    open()
    await userEvent.click(button())
    await userEvent.keyboard('{ArrowUp}{Escape}')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(button()).toHaveFocus()
    expect(htmlTheme()).toBe('light')
  })

  it('a click outside closes without a change', async () => {
    open()
    await userEvent.click(button())
    await userEvent.click(screen.getByText('Поза меню'))
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(htmlTheme()).toBe('light')
  })
})
