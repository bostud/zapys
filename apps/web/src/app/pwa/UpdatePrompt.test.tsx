import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { UpdatePrompt } from './UpdatePrompt'

const sw = vi.hoisted(() => ({
  needRefresh: false,
  setNeedRefresh: vi.fn(),
  updateServiceWorker: vi.fn(),
}))

vi.mock('virtual:pwa-register/react', () => ({
  useRegisterSW: () => ({
    needRefresh: [sw.needRefresh, sw.setNeedRefresh],
    offlineReady: [false, vi.fn()],
    updateServiceWorker: sw.updateServiceWorker,
  }),
}))

describe('UpdatePrompt', () => {
  beforeEach(() => {
    sw.needRefresh = false
    vi.clearAllMocks()
  })

  it('renders nothing while no new version is waiting', () => {
    const { container } = render(<UpdatePrompt />)
    expect(container).toBeEmptyDOMElement()
  })

  // design-system: «Контраст тексту». The toast is inverted, so a bare button would
  // inherit its text colour and blend with the button's own background.
  it('styles both actions as .btn, which sets its own readable text colour', () => {
    sw.needRefresh = true
    render(<UpdatePrompt />)

    for (const name of ['Оновити', 'Пізніше']) {
      expect(screen.getByRole('button', { name })).toHaveClass('btn')
    }
  })

  it('offers the new version and activates it only on user action', async () => {
    sw.needRefresh = true
    render(<UpdatePrompt />)

    expect(screen.getByRole('alert')).toHaveTextContent('Доступна нова версія')
    expect(sw.updateServiceWorker).not.toHaveBeenCalled()

    await userEvent.click(screen.getByRole('button', { name: 'Оновити' }))
    expect(sw.updateServiceWorker).toHaveBeenCalledWith(true)
  })

  it('can be dismissed without updating', async () => {
    sw.needRefresh = true
    render(<UpdatePrompt />)
    await userEvent.click(screen.getByRole('button', { name: 'Пізніше' }))
    expect(sw.setNeedRefresh).toHaveBeenCalledWith(false)
    expect(sw.updateServiceWorker).not.toHaveBeenCalled()
  })
})
