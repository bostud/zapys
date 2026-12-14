import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ServicesSection } from './ServicesSection'
import { fakeServicesApi, renderWithRouter } from './testKit'

const section = <ServicesSection tz="Europe/Kyiv" now={new Date('2026-05-14T12:00:00Z')} />

describe('ServiceForm', () => {
  it('creates a service with the price in minor units and a 5-minute step duration', async () => {
    const api = fakeServicesApi([])
    renderWithRouter(section, '/service/services/new')

    await userEvent.type(await screen.findByLabelText('Назва'), 'Манікюр')
    await userEvent.type(screen.getByLabelText('Вартість'), '600,50')
    const duration = screen.getByLabelText('Тривалість')
    expect(screen.getByRole('option', { name: '1 год 30 хв' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: '7 хв' })).not.toBeInTheDocument()
    await userEvent.selectOptions(duration, '1 год 30 хв')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent(/^\/service\/services$/),
    )
    expect(api.requests.find((r) => r.method === 'POST')?.body).toEqual({
      name: 'Манікюр',
      price: 60050,
      durationMinutes: 90,
    })
    expect(await screen.findByText('Манікюр')).toBeInTheDocument()
  })

  it('rejects a malformed price before sending', async () => {
    const api = fakeServicesApi([])
    renderWithRouter(section, '/service/services/new')
    await userEvent.type(await screen.findByLabelText('Назва'), 'Манікюр')
    await userEvent.type(screen.getByLabelText('Вартість'), '6,005')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByText('Вкажіть суму, наприклад 600 або 600,50')).toBeInTheDocument()
    expect(screen.getByLabelText('Вартість')).toHaveAttribute('aria-invalid', 'true')
    expect(api.requests.some((r) => r.method === 'POST')).toBe(false)
  })

  it('shows a taken name next to the name field', async () => {
    fakeServicesApi([{ name: 'Манікюр' }])
    renderWithRouter(section, '/service/services/new')
    await userEvent.type(await screen.findByLabelText('Назва'), ' манікюр ')
    await userEvent.type(screen.getByLabelText('Вартість'), '100')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByText('Послуга з такою назвою вже є')).toBeInTheDocument()
    expect(screen.getByLabelText('Назва')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByTestId('location')).toHaveTextContent('/service/services/new')
  })

  it('edits the price of a service', async () => {
    const api = fakeServicesApi([{ id: 's1', name: 'Манікюр', price: 60000, durationMinutes: 90 }])
    renderWithRouter(section, '/service/services/s1/edit')

    const price = await screen.findByLabelText('Вартість')
    expect(price).toHaveValue('600,00')
    expect(screen.getByLabelText('Тривалість')).toHaveDisplayValue('1 год 30 хв')
    await userEvent.clear(price)
    await userEvent.type(price, '650')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent(/^\/service\/services$/),
    )
    expect(api.requests.find((r) => r.method === 'PATCH')?.body).toEqual({
      name: 'Манікюр',
      price: 65000,
      durationMinutes: 90,
    })
  })

  it('deactivates and activates a service', async () => {
    const api = fakeServicesApi([{ id: 's1', name: 'Педикюр' }])
    renderWithRouter(section, '/service/services/s1/edit')

    await userEvent.click(await screen.findByRole('button', { name: 'Деактивувати' }))
    expect(await screen.findByRole('button', { name: 'Активувати' })).toBeInTheDocument()
    expect(
      screen.getByText('Неактивна послуга не пропонується для нових записів.'),
    ).toBeInTheDocument()
    expect(api.services[0]!.active).toBe(false)

    await userEvent.click(screen.getByRole('button', { name: 'Активувати' }))
    expect(await screen.findByRole('button', { name: 'Деактивувати' })).toBeInTheDocument()
    expect(api.services[0]!.active).toBe(true)
  })

  it('shows «not found» for an unknown service', async () => {
    fakeServicesApi([])
    renderWithRouter(section, '/service/services/nope/edit')
    expect(await screen.findByRole('heading', { name: 'Послугу не знайдено' })).toBeInTheDocument()
  })
})
