import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '../../services/ui/testKit'
import type { ItemRow } from '../domain/item'
import { ItemPicker } from './ItemPicker'
import { fakeStorageApi } from './testKit'

function Harness() {
  const [picked, setPicked] = useState<ItemRow | null>(null)
  return (
    <>
      <ItemPicker value={picked?.id ?? null} onChange={setPicked} />
      <p data-testid="picked">{picked ? `${picked.name} ${picked.quantity}` : ''}</p>
    </>
  )
}

describe('ItemPicker', () => {
  it('offers only active items in stock, with their price and stock', async () => {
    fakeStorageApi([
      { id: 'i1', name: 'Крем для рук', quantity: 10, sellPrice: 20000 },
      { id: 'i2', name: 'Пилка', quantity: 0 },
      { id: 'i3', name: 'Старий лак', quantity: 5, archived: true },
    ])
    renderWithRouter(<Harness />, '/service/sales/new', '/service/sales/*')
    const select = screen.getByRole('combobox', { name: 'Товар' })
    const option = await within(select).findByRole('option', { name: /Крем для рук/ })
    expect(option.textContent!.replace(/\u00a0/g, ' ')).toBe('Крем для рук · 200,00 грн · 10 шт')
    expect(within(select).queryByRole('option', { name: /Пилка/ })).not.toBeInTheDocument()
    expect(within(select).queryByRole('option', { name: /Старий лак/ })).not.toBeInTheDocument()

    await userEvent.selectOptions(select, option)
    expect(screen.getByTestId('picked')).toHaveTextContent('Крем для рук 10')
  })
})
