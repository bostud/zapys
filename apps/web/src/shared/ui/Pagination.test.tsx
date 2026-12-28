import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { Pagination } from './Pagination'

const show = (page: number, total: number) => {
  const onSelect = vi.fn()
  render(
    <Pagination label="Сторінки" page={page} pageSize={20} total={total} onSelect={onSelect} />,
  )
  return onSelect
}
const button = (name: string) => screen.getByRole('button', { name })

describe('Pagination', () => {
  it('shows the position and goes both ways from a middle page', async () => {
    const onSelect = show(2, 57)
    expect(screen.getByRole('navigation', { name: 'Сторінки' })).toHaveTextContent('21–40 із 57')
    await userEvent.click(button('Наступна'))
    await userEvent.click(button('Попередня'))
    expect(onSelect.mock.calls).toEqual([[3], [1]])
  })

  it('stops at the first and the last page', () => {
    show(1, 57)
    expect(button('Попередня')).toBeDisabled()
    expect(button('Наступна')).toBeEnabled()
  })

  it('ends the last page with the total', () => {
    show(3, 57)
    expect(screen.getByText('41–57 із 57')).toBeInTheDocument()
    expect(button('Наступна')).toBeDisabled()
    expect(button('Попередня')).toBeEnabled()
  })

  it('has no buttons when everything fits one page, and nothing at all without rows', () => {
    show(1, 20)
    expect(screen.getByText('1–20 із 20')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('goes to the last page that exists', () => {
    expect(show(5, 57)).toHaveBeenCalledWith(3, { replace: true })
  })

  it('renders nothing without rows', () => {
    const onSelect = show(5, 0)
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument()
    expect(onSelect).not.toHaveBeenCalled()
  })
})
