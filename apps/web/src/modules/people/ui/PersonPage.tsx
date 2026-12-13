import { Link, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { formatDate } from '../../../shared/format/date'
import { formatMoney } from '../../../shared/format/money'
import { QueryView } from '../../../shared/ui/QueryView'
import { displayPhone } from '../application/phone'
import type { Activity, Platform } from '../domain/person'
import { usePerson, useSetArchived } from './queries'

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
            <Link to="/people">← Люди</Link>
          </p>
          <div className="section__toolbar">
            <h2>{p.fullName}</h2>
            {p.archived && <span className="badge">У архіві</span>}
          </div>

          {p.phone && (
            <p>
              <a href={`tel:${p.phone}`}>{displayPhone(p.phone)}</a>
            </p>
          )}
          {p.socialLinks.length > 0 && (
            <ul className="person__links" aria-label="Соцмережі">
              {p.socialLinks.map((l) => (
                <li key={l.url}>
                  <a
                    href={l.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    data-platform={l.platform}
                  >
                    {platformNames[l.platform]}: {l.url.replace(/^https?:\/\//, '')}
                  </a>
                </li>
              ))}
            </ul>
          )}
          {p.referredBy && (
            <p>
              <span>Від:</span>{' '}
              <Link to={`/people/${p.referredBy.id}`}>{p.referredBy.fullName}</Link>
            </p>
          )}

          <h3>Привела</h3>
          {p.referrals.length === 0 ? (
            <p className="state state--empty">Ще нікого не привела.</p>
          ) : (
            <ul aria-label="Привела">
              {p.referrals.map((r) => (
                <li key={r.id}>
                  <Link to={`/people/${r.id}`}>
                    {r.fullName}
                    {r.archived && ' (архів)'}
                  </Link>
                </li>
              ))}
            </ul>
          )}

          <ActivitySummary activity={p.activity} />

          <div className="actions">
            <Link className="button" to={`/people/${p.id}/edit`}>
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
        </section>
      )}
    </QueryView>
  )
}

function ActivitySummary({ activity: a }: { activity: Activity }) {
  const dash = '—'
  const rows: [string, string][] = [
    [
      'Остання послуга',
      a.lastService ? `${a.lastService.name ?? ''}, ${formatDate(a.lastService.date)}` : dash,
    ],
    ['Останній візит', a.lastVisitDate ? formatDate(a.lastVisitDate) : dash],
    [
      'Останній продаж',
      a.lastSale
        ? [formatDate(a.lastSale.date), a.lastSale.amount && formatMoney(a.lastSale.amount)]
            .filter(Boolean)
            .join(', ')
        : dash,
    ],
    ['Усього послуг', String(a.totalServices)],
    ['Усього візитів', String(a.totalVisits)],
    ['Усього продажів', String(a.totalSales)],
  ]
  return (
    <section aria-label="Зведення активності" className="activity">
      <h3>Зведення активності</h3>
      <dl>
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

export function PersonNotFound() {
  return (
    <section className="section">
      <h2>Людину не знайдено</h2>
      <Link to="/people">До списку людей</Link>
    </section>
  )
}
