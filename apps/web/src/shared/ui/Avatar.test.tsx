import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Avatar } from './Avatar'
import { initials } from './initials'

describe('initials', () => {
  it.each([
    ['Олена Коваль', 'ОК'],
    ['Мирослава', 'М'],
    ['  олена   коваль  ', 'ОК'],
    ['Анна Марія Шевченко', 'АМ'],
    ['', ''],
  ])('%j → %j', (name, expected) => {
    expect(initials(name)).toBe(expected)
  })
})

describe('Avatar', () => {
  it('shows the initials and is hidden from assistive tech (the name is next to it)', () => {
    const { container } = render(<Avatar name="Олена Коваль" />)
    const avatar = container.querySelector('.avatar')
    expect(avatar).toHaveTextContent('ОК')
    expect(avatar).toHaveAttribute('aria-hidden', 'true')
    expect(screen.queryByText('ОК', { ignore: '[aria-hidden]' })).toBeNull()
  })
})
