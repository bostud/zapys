import { act, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, useNavigate, useSearchParams } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useAddressDraft } from './useAddressDraft'

function Probe() {
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const { draft, edit, apply } = useAddressDraft({ q: params.get('q') ?? '' }, (next, options) =>
    setParams(next.q ? next : {}, options),
  )
  return (
    <>
      <input aria-label="q" value={draft.q} onChange={(e) => edit({ q: e.target.value })} />
      <button onClick={() => apply({ q: '' })}>reset</button>
      <button onClick={() => navigate(-1)}>back</button>
      <output>{params.toString()}</output>
    </>
  )
}

const field = () => screen.getByLabelText('q')
const type = (value: string) => fireEvent.change(field(), { target: { value } })
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))
const address = () => screen.getByRole('status').textContent

describe('useAddressDraft', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    render(
      <MemoryRouter initialEntries={['/?q=old']}>
        <Probe />
      </MemoryRouter>,
    )
  })
  afterEach(() => vi.useRealTimers())

  it('writes the address after a pause, once', () => {
    type('a')
    wait(200)
    type('ab')
    wait(200)
    expect(field()).toHaveValue('ab')
    expect(address()).toBe('q=old')
    wait(50)
    expect(address()).toBe('q=ab')
  })

  it('keeps what was typed while the previous value reached the address', () => {
    type('a')
    wait(250)
    type('ab')
    expect(address()).toBe('q=a')
    expect(field()).toHaveValue('ab')
    wait(250)
    expect(address()).toBe('q=ab')
  })

  it('applies a button at once and drops the pending typing', () => {
    type('a')
    click('reset')
    expect(address()).toBe('')
    wait(1000)
    expect(address()).toBe('')
    expect(field()).toHaveValue('')
  })

  it('follows the address back, dropping the pending typing', () => {
    click('reset')
    type('a')
    click('back')
    expect(field()).toHaveValue('old')
    wait(1000)
    expect(address()).toBe('q=old')
    expect(field()).toHaveValue('old')
  })
})
