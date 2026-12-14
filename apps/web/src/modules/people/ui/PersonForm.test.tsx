import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { PeopleSection } from './PeopleSection'
import { fakePeopleApi, renderWithRouter } from './testKit'

describe('PersonForm', () => {
  it('formats the phone as typed, starting from +380', async () => {
    fakePeopleApi([])
    renderWithRouter(<PeopleSection />, '/service/people/new')
    const phone = await screen.findByLabelText('Телефон')
    expect(phone).toHaveValue('+380')
    await userEvent.type(phone, '671234567')
    expect(phone).toHaveValue('+380 67 123 4567')
  })

  it('rejects an invalid phone before sending', async () => {
    const api = fakePeopleApi([])
    renderWithRouter(<PeopleSection />, '/service/people/new')
    await userEvent.type(await screen.findByLabelText("Повне ім'я"), 'Олена')
    await userEvent.type(screen.getByLabelText('Телефон'), '12')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByText('Некоректний номер телефону')).toBeInTheDocument()
    expect(api.requests.filter((r) => r.method === 'POST')).toHaveLength(0)
  })

  it('creates a person with links and a referrer, then opens the card', async () => {
    const api = fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<PeopleSection />, '/service/people/new')

    await userEvent.type(await screen.findByLabelText("Повне ім'я"), 'Ірина Бойко')
    await userEvent.type(screen.getByLabelText('Телефон'), '501112233')
    await userEvent.click(screen.getByRole('button', { name: 'Додати посилання' }))
    await userEvent.type(screen.getByLabelText('Посилання 1'), 'https://instagram.com/irina')
    await userEvent.click(screen.getByRole('button', { name: 'Додати посилання' }))
    await userEvent.type(screen.getByLabelText('Посилання 2'), 'https://example.com/x')
    await userEvent.click(screen.getByRole('button', { name: 'Видалити посилання 2' }))

    await userEvent.type(screen.getByRole('combobox', { name: 'Від кого' }), 'Оле')
    await userEvent.click(await screen.findByRole('option', { name: 'Олена Коваль' }))

    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent('/service/people/p2'),
    )
    const sent = api.requests.find((r) => r.method === 'POST')!.body
    expect(sent).toEqual({
      fullName: 'Ірина Бойко',
      phone: '+380 50 111 2233',
      socialLinks: ['https://instagram.com/irina'],
      referredById: 'p1',
    })
  })

  it('shows API field errors next to the fields and keeps the input', async () => {
    fakePeopleApi([])
    renderWithRouter(<PeopleSection />, '/service/people/new')
    const name = await screen.findByLabelText("Повне ім'я")
    await userEvent.type(name, '   ')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByText("Вкажіть ім'я")).toBeInTheDocument()
    expect(name).toHaveAttribute('aria-invalid', 'true')
  })

  it('edits an existing person', async () => {
    const api = fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль', phone: '+380671234567' }])
    renderWithRouter(<PeopleSection />, '/service/people/p1/edit')

    const phone = await screen.findByLabelText('Телефон')
    await waitFor(() => expect(phone).toHaveValue('+380 67 123 4567'))
    await userEvent.clear(phone)
    await userEvent.type(phone, '+380500000000')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent(/^\/service\/people\/p1$/),
    )
    expect(api.people[0]!.phone).toBe('+380500000000')
  })
})
