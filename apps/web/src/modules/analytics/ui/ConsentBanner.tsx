import { useId } from 'react'
import { useConsent } from './analyticsContext'

const CURRENT = { granted: 'Зараз аналітику дозволено.', denied: 'Зараз аналітику відхилено.' }

/**
 * Asks for consent to analytics cookies (usage-analytics spec «Згода за
 * замовчуванням не надана»). Both answers look the same: neither is nudged.
 */
export function ConsentBanner() {
  const consent = useConsent()
  const titleId = useId()
  if (!consent?.bannerOpen) return null
  const { choice, choose } = consent

  return (
    <section role="region" aria-labelledby={titleId} className="consent-banner">
      <div className="consent-banner__text">
        <h2 id={titleId}>Cookies аналітики</h2>
        <p>
          Ми рахуємо відвідування й основні дії в Google Analytics, щоб покращувати портал. Cookies
          аналітики з'являються лише з вашої згоди. Імена, телефони, суми й інші дані записів не
          передаються.
        </p>
        {choice && <p>{CURRENT[choice]}</p>}
      </div>
      <div className="consent-banner__actions">
        <button type="button" className="btn" onClick={() => choose('denied')}>
          Відхилити
        </button>
        <button type="button" className="btn" onClick={() => choose('granted')}>
          Прийняти
        </button>
      </div>
    </section>
  )
}

/** Reopens the choice from any page; there only while analytics is on. */
export function CookiesLink() {
  const consent = useConsent()
  if (!consent) return null
  return (
    <footer className="shell__footer">
      <button type="button" className="link-button" onClick={consent.openBanner}>
        Cookies
      </button>
    </footer>
  )
}
