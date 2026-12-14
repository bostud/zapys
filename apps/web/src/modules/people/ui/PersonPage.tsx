import { Link, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { Avatar } from '../../../shared/ui/Avatar'
import { QueryView } from '../../../shared/ui/QueryView'
import { StatCard } from '../../../shared/ui/StatCard'
import { displayPhone } from '../application/phone'
import type { Activity, Platform } from '../domain/person'
import { usePerson, useSetArchived } from './queries'
import { servicePath } from '../../../shared/routes'

const platformNames: Record<Platform, string> = {
  instagram: 'Instagram',
  facebook: 'Facebook',
  telegram: 'Telegram',
  tiktok: 'TikTok',
  viber: 'Viber',
  other: 'Посилання',
}

export function PersonPage() {
  const { id = '' } = useParams()
  const query = usePerson(id)
  const setArchived = useSetArchived(id)

  if (query.error instanceof ApiError && query.error.status === 404) return <PersonNotFound />

  return (
    <QueryView query={query}>
      {(p) => (
        <section className="section person">
          <p>
            <Link to={servicePath('/people')}>← Люди</Link>
          </p>
          <header className="person__head">
            <Avatar name={p.fullName} />
            <h2>{p.fullName}</h2>
            {p.archived && <span className="badge">У архіві</span>}
            {p.phone && <p className="person__phone">{displayPhone(p.phone)}</p>}
            {(p.phone || p.socialLinks.length > 0) && (
              <ul className="person__contacts" aria-label="Зв’язок">
                {p.phone && (
                  <li>
                    <a className="btn btn--soft" href={`tel:${p.phone}`}>
                      Подзвонити
                    </a>
                  </li>
                )}
                {p.socialLinks.map((l) => (
                  <li key={l.url}>
                    <a
                      className="btn btn--soft"
                      href={l.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      data-platform={l.platform}
                      title={l.url.replace(/^https?:\/\//, '')}
                    >
                      {platformNames[l.platform]}
                    </a>
                  </li>
                ))}
              </ul>
            )}
          </header>

          <ActivitySummary activity={p.activity} />

          {p.referredBy && (
            <p>
              <span>Від:</span>{' '}
              <Link to={servicePath(`/people/${p.referredBy.id}`)}>{p.referredBy.fullName}</Link>
            </p>
          )}

          <h3>Привела</h3>
          {p.referrals.length === 0 ? (
            <p className="state state--empty">Ще нікого не привела.</p>
          ) : (
            <ul aria-label="Привела">
              {p.referrals.map((r) => (
                <li key={r.id}>
                  <Link to={servicePath(`/people/${r.id}`)}>
                    {r.fullName}
                    {r.archived && ' (архів)'}
                  </Link>
                </li>
              ))}
            </ul>
          )}

          <div className="actions">
            <Link className="button" to={servicePath(`/people/${p.id}/edit`)}>
              Редагувати
            </Link>
            <button
              type="button"
              disabled={setArchived.isPending}
              onClick={() => setArchived.mutate(!p.archived)}
            >
              {p.archived ? 'Відновити' : 'Архівувати'}
            </button>
          </div>
          {setArchived.isError && (
            <p role="alert" className="field-error">
              Не вдалося змінити. Спробуйте ще раз.
            </p>
          )}
          {!p.archived && (
            <div className="sticky-action">
              <Link
                className="btn btn--primary btn--block"
                to={servicePath(
                  `/calendar?${new URLSearchParams({ view: 'day', person: p.id, personName: p.fullName })}`,
                )}
              >
                Записати
              </Link>
            </div>
          )}
        </section>
      )}
    </QueryView>
  )
}

function ActivitySummary({ activity: a }: { activity: Activity }) {
  const dash = '—'
  const events: [string, string][] = [
    ['Останній візит', a.lastVisitDate ? formatDate(a.lastVisitDate) : dash],
    [
      'Остання послуга',
      a.lastService ? `${a.lastService.name ?? ''}, ${formatDate(a.lastService.date)}` : dash,
    ],
    [
      'Останній продаж',
      a.lastSale
        ? [formatDate(a.lastSale.date), a.lastSale.amount && formatMoney(a.lastSale.amount)]
            .filter(Boolean)
            .join(', ')
        : dash,
    ],
  ]
  return (
    <>
      <section aria-label="Зведення активності" className="person__stats">
        <dl className="stat-grid">
          <StatCard label="Візити" value={a.totalVisits} />
          <StatCard label="Послуги" value={a.totalServices} />
          <StatCard label="Продажі" value={a.totalSales} />
        </dl>
      </section>
      <section aria-labelledby="person-events" className="person__events card">
        <h3 id="person-events">Останні події</h3>
        <dl>
          {events.map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      </section>
    </>
  )
}

export function PersonNotFound() {
  return (
    <section className="section">
      <h2>Людину не знайдено</h2>
      <Link to={servicePath('/people')}>До списку людей</Link>
    </section>
  )
}
