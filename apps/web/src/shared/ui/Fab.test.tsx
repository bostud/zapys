import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { describe, expect, it } from 'vitest'
import { Fab } from './Fab'

const actions = [
  { to: '/service/calendar?view=day', label: 'Новий запис' },
  { to: '/service/people/new', label: 'Нова людина' },
  { to: '/service/sales/new', label: 'Новий продаж' },
]

function renderFab() {
  render(
    <MemoryRouter initialEntries={['/']}>
      <Routes>
        <Route
          path="/"
          element={
            <>
              <p>Головна</p>
              <Fab label="Швидкі дії" actions={actions} />
            </>
          }
        />
        <Route path="/service/people/new" element={<p>Форма людини</p>} />
      </Routes>
    </MemoryRouter>,
  )
  return screen.getByRole('button', { name: 'Швидкі дії' })
}

describe('Fab', () => {
  it('opens a menu of links and focuses the first one', async () => {
    const button = renderFab()
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('link', { name: 'Нова людина' })).toBeNull()

    await userEvent.click(button)

    expect(button).toHaveAttribute('aria-expanded', 'true')
    const links = screen.getAllByRole('link')
    expect(links.map((l) => l.textContent)).toEqual(['Новий запис', 'Нова людина', 'Новий продаж'])
    expect(links[0]).toHaveFocus()
  })

  it('closes on Escape and returns focus to the button', async () => {
    const button = renderFab()
    await userEvent.click(button)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('link', { name: 'Новий запис' })).toBeNull()
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(button).toHaveFocus()
  })

  it('closes on a click outside', async () => {
    const button = renderFab()
    await userEvent.click(button)
    await userEvent.click(screen.getByText('Головна'))
    expect(screen.queryByRole('link', { name: 'Новий запис' })).toBeNull()
  })

  it('follows the chosen action', async () => {
    renderFab()
    await userEvent.click(screen.getByRole('button', { name: 'Швидкі дії' }))
    await userEvent.click(screen.getByRole('link', { name: 'Нова людина' }))
    expect(screen.getByText('Форма людини')).toBeInTheDocument()
  })
})
