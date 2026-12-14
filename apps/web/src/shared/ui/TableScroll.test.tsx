import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { TableScroll } from './TableScroll'

describe('TableScroll', () => {
  it('wraps a wide table in a named region that the keyboard can scroll', () => {
    render(
      <TableScroll label="Склад">
        <table aria-label="Склад">
          <tbody>
            <tr>
              <td>Крем</td>
            </tr>
          </tbody>
        </table>
      </TableScroll>,
    )

    const region = screen.getByRole('region', { name: 'Таблиця «Склад»' })
    expect(region).toHaveAttribute('tabindex', '0')
    expect(region).toHaveClass('table-scroll')
    expect(region).toContainElement(screen.getByRole('table', { name: 'Склад' }))
  })
})
