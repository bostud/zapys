import { render, renderHook, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode, type ReactNode } from 'react'
import { Link, MemoryRouter, useNavigate } from 'react-router'
import { describe, expect, it } from 'vitest'
import { noopAnalytics } from '../application/ports'
import { AnalyticsProvider } from './AnalyticsProvider'
import { useAnalytics } from './analyticsContext'
import { ConsentBanner, CookiesLink } from './ConsentBanner'
import { fakeAnalytics } from '../../../test/fakeAnalytics'
import { TrackPageViews } from './TrackPageViews'

const UUID = '7f3c2a9e-1b4d-4c8e-9a2f-5d6e7f8a9b0c'

describe('useAnalytics', () => {
  it('is the noop analytics outside a provider', () => {
    const { result } = renderHook(() => useAnalytics())
    expect(result.current).toBe(noopAnalytics)
  })

  it('is the provided analytics inside one', () => {
    const analytics = fakeAnalytics()
    const wrapper = ({ children }: { children: ReactNode }) => (
      <AnalyticsProvider analytics={analytics}>{children}</AnalyticsProvider>
    )
    const { result } = renderHook(() => useAnalytics(), { wrapper })
    expect(result.current).toBe(analytics)
  })
})

describe('TrackPageViews', () => {
  function Nav() {
    const navigate = useNavigate()
    return (
      <>
        <Link to="/service/people">Люди</Link>
        <Link to={`/service/people/${UUID}/edit`}>Олена</Link>
        <button onClick={() => navigate('/service/people?q=Олена')}>Пошук</button>
        <button onClick={() => navigate('/service/people#top')}>Вгору</button>
      </>
    )
  }

  function renderAt(analytics = fakeAnalytics(), path = '/service') {
    render(
      <StrictMode>
        <MemoryRouter initialEntries={[path]}>
          <AnalyticsProvider analytics={analytics}>
            <TrackPageViews />
            <Nav />
          </AnalyticsProvider>
        </MemoryRouter>
      </StrictMode>,
    )
    return analytics
  }

  it('sends one view on the first open, even in StrictMode', () => {
    const analytics = renderAt(fakeAnalytics(), `/service/sales/${UUID}?tab=items`)
    expect(analytics.pageView.mock.calls).toEqual([['/service/sales/:id']])
  })

  it('sends a view for each new path, with record IDs replaced', async () => {
    const analytics = renderAt()
    await userEvent.click(screen.getByRole('link', { name: 'Люди' }))
    await userEvent.click(screen.getByRole('link', { name: 'Олена' }))
    expect(analytics.pageView.mock.calls).toEqual([
      ['/service'],
      ['/service/people'],
      ['/service/people/:id/edit'],
    ])
  })

  it('sends no view when only the query or the hash changes', async () => {
    const analytics = renderAt(fakeAnalytics(), '/service/people')
    await userEvent.click(screen.getByRole('button', { name: 'Пошук' }))
    await userEvent.click(screen.getByRole('button', { name: 'Вгору' }))
    expect(analytics.pageView.mock.calls).toEqual([['/service/people']])
  })
})

describe('ConsentBanner', () => {
  function renderBanner(analytics: Parameters<typeof AnalyticsProvider>[0]['analytics']) {
    render(
      <AnalyticsProvider analytics={analytics}>
        <ConsentBanner />
        <CookiesLink />
      </AnalyticsProvider>,
    )
  }
  const banner = () => screen.queryByRole('region', { name: 'Cookies аналітики' })

  it('asks when analytics is on and nothing was chosen', () => {
    renderBanner(fakeAnalytics())
    expect(banner()).toBeInTheDocument()
  })

  it('is not there when analytics is off', () => {
    renderBanner(noopAnalytics)
    expect(banner()).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Cookies' })).not.toBeInTheDocument()
  })

  it('is not there once the user has chosen', () => {
    renderBanner(fakeAnalytics('denied'))
    expect(banner()).not.toBeInTheDocument()
  })

  it.each([
    ['Прийняти', 'granted'],
    ['Відхилити', 'denied'],
  ] as const)('«%s» keeps the choice and closes', async (label, choice) => {
    const analytics = fakeAnalytics()
    renderBanner(analytics)
    await userEvent.click(screen.getByRole('button', { name: label }))
    expect(analytics.setConsent).toHaveBeenCalledWith(choice)
    expect(banner()).not.toBeInTheDocument()
  })

  it('offers both answers alike and works from the keyboard', async () => {
    const analytics = fakeAnalytics()
    renderBanner(analytics)
    const accept = screen.getByRole('button', { name: 'Прийняти' })
    const refuse = screen.getByRole('button', { name: 'Відхилити' })
    expect(accept.className).toBe(refuse.className)

    await userEvent.tab()
    expect(refuse).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    expect(analytics.setConsent).toHaveBeenCalledWith('denied')
  })

  it('«Cookies» reopens the choice and shows the current one', async () => {
    const analytics = fakeAnalytics('granted')
    renderBanner(analytics)
    await userEvent.click(screen.getByRole('button', { name: 'Cookies' }))

    expect(banner()).toBeInTheDocument()
    expect(screen.getByText('Зараз аналітику дозволено.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Відхилити' }))
    expect(analytics.setConsent).toHaveBeenCalledWith('denied')
    expect(banner()).not.toBeInTheDocument()
  })
})
