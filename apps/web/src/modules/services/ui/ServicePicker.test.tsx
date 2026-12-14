import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { Service } from '../domain/service'
import { ServicePicker } from './ServicePicker'
import { fakeServicesApi, renderWithRouter } from './testKit'

function Harness() {
  const [picked, setPicked] = useState<Service | null>(null)
  return (
    <>
      <ServicePicker value={picked?.id ?? null} onChange={setPicked} />
      <p>
        Вибрано: {picked ? `${picked.name} ${picked.price.amount} ${picked.durationMinutes}` : '—'}
      </p>
    </>
  )
}

describe('ServicePicker', () => {
  it('offers only active services with price and duration', async () => {
    const api = fakeServicesApi([
      { id: 's1', name: 'Манікюр', price: 60000, durationMinutes: 90 },
      { id: 's2', name: 'Педикюр', active: false },
    ])
    renderWithRouter(<Harness />, '/service/calendar', '/service/calendar')

    const picker = await screen.findByRole('combobox', { name: 'Послуга' })
    const option = await screen.findByRole('option', { name: /Манікюр/ })
    expect(option.textContent?.replace(/\s/g, ' ')).toBe('Манікюр · 600,00 грн · 1 год 30 хв')
    expect(screen.queryByRole('option', { name: /Педикюр/ })).not.toBeInTheDocument()
    expect(api.requests[0]!.url.searchParams.get('active')).toBeNull()

    await userEvent.selectOptions(picker, option)
    expect(screen.getByText('Вибрано: Манікюр 60000 90')).toBeInTheDocument()
  })

  it('keeps showing the current service of a record even if it is inactive', async () => {
    fakeServicesApi([{ id: 's1', name: 'Манікюр' }])
    renderWithRouter(
      <ServicePicker
        value="s9"
        current={{ id: 's9', name: 'Стара послуга' }}
        onChange={() => {}}
      />,
      '/service/calendar',
      '/service/calendar',
    )
    expect(await screen.findByRole('combobox', { name: 'Послуга' })).toHaveDisplayValue(
      'Стара послуга (неактивна)',
    )
  })
})
