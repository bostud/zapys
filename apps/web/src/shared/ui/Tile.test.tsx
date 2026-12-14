import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { StatCard } from './StatCard'
import { Tile } from './Tile'

const Icon = () => <svg data-testid="icon" />

function renderTile(count?: number) {
  return render(
    <MemoryRouter>
      <Tile to="/service/calendar" title="Календар" icon={Icon} count={count} />
    </MemoryRouter>,
  )
}

describe('Tile', () => {
  it('is a link to its section with an icon, a title and a count', () => {
    renderTile(2)
    const link = screen.getByRole('link', { name: /Календар/ })
    expect(link).toHaveAttribute('href', '/service/calendar')
    expect(link).toHaveTextContent('2')
    expect(screen.getByTestId('icon')).toBeInTheDocument()
  })

  it('shows no number when the count is unknown', () => {
    renderTile(undefined)
    const link = screen.getByRole('link', { name: 'Календар' })
    expect(link).not.toHaveTextContent(/\d/)
  })

  it('shows a zero count', () => {
    renderTile(0)
    expect(screen.getByRole('link', { name: /Календар/ })).toHaveTextContent('0')
  })
})

describe('StatCard', () => {
  it('pairs a label with its value', () => {
    render(
      <dl>
        <StatCard label="Візити" value={2} />
      </dl>,
    )
    expect(screen.getByRole('term')).toHaveTextContent('Візити')
    expect(screen.getByRole('definition')).toHaveTextContent('2')
  })
})
