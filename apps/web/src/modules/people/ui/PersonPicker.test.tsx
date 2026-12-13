import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { PersonRef } from '../domain/person'
import { PersonPicker } from './PersonPicker'
import { fakePeopleApi, renderWithRouter } from './testKit'

function Harness({ allowCreate = true }: { allowCreate?: boolean }) {
  const [value, setValue] = useState<PersonRef | null>(null)
  return (
    <>
      <PersonPicker label="Клієнт" value={value} onChange={setValue} allowCreate={allowCreate} />
      <output data-testid="value">{value ? `${value.id}:${value.fullName}` : 'none'}</output>
    </>
  )
}

describe('PersonPicker', () => {
  it('offers only active people', async () => {
    fakePeopleApi([
      { id: 'p1', fullName: 'Олена Коваль' },
      { id: 'p2', fullName: 'Олена Архівна', archived: true },
    ])
    renderWithRouter(<Harness />, '/x', '*')

    await userEvent.type(screen.getByRole('combobox', { name: 'Клієнт' }), 'Олена')
    expect(await screen.findByRole('option', { name: 'Олена Коваль' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Олена Архівна' })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('option', { name: 'Олена Коваль' }))
    expect(screen.getByTestId('value')).toHaveTextContent('p1:Олена Коваль')
    expect(screen.getByRole('combobox', { name: 'Клієнт' })).toHaveValue('Олена Коваль')
  })

  it('creates a person from the typed name and selects them', async () => {
    const api = fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<Harness />, '/x', '*')

    await userEvent.type(screen.getByRole('combobox', { name: 'Клієнт' }), 'Марта Лис')
    await userEvent.click(await screen.findByRole('option', { name: 'Додати «Марта Лис»' }))

    expect(await screen.findByTestId('value')).toHaveTextContent('p2:Марта Лис')
    expect(api.people.map((p) => p.fullName)).toContain('Марта Лис')
  })

  it('can be cleared', async () => {
    fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<Harness allowCreate={false} />, '/x', '*')
    await userEvent.type(screen.getByRole('combobox', { name: 'Клієнт' }), 'Оле')
    await userEvent.click(await screen.findByRole('option', { name: 'Олена Коваль' }))
    await userEvent.click(screen.getByRole('button', { name: 'Очистити: Клієнт' }))
    expect(screen.getByTestId('value')).toHaveTextContent('none')
    expect(screen.queryByRole('option', { name: /Додати/ })).not.toBeInTheDocument()
  })
})
