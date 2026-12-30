import { render, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { StatsApi } from '../application/ports'
import { PortalStats } from './PortalStats'

const api = (portal: StatsApi['portal']): StatsApi => ({ portal })
const block = () => screen.getByRole('region', { name: 'Zapys у цифрах' })
const labels = () =>
  within(block())
    .getAllByRole('term')
    .map((t) => t.textContent)
const values = () =>
  within(block())
    .getAllByRole('definition')
    .map((d) => d.textContent)

describe('PortalStats', () => {
  it('shows dashes under the labels while the totals load', () => {
    render(<PortalStats api={api(() => new Promise(() => {}))} />)
    expect(labels()).toEqual(['Користувачів', 'Організацій', 'Записів'])
    expect(values()).toEqual(['—', '—', '—'])
  })

  it('shows whole numbers with a space between thousands', async () => {
    render(
      <PortalStats
        api={api(() => Promise.resolve({ users: 1234, organizations: 87, records: 15020 }))}
      />,
    )
    await waitFor(() => expect(values()).toEqual(['1\u00a0234', '87', '15\u00a0020']))
  })

  it('shows zeros of an empty portal', async () => {
    render(
      <PortalStats api={api(() => Promise.resolve({ users: 0, organizations: 0, records: 0 }))} />,
    )
    await waitFor(() => expect(values()).toEqual(['0', '0', '0']))
  })

  it('disappears without a word when the totals cannot be loaded', async () => {
    const { container } = render(<PortalStats api={api(() => Promise.reject(new Error('down')))} />)
    await waitFor(() => expect(container).toBeEmptyDOMElement())
  })
})
