import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { formatDate } from '../../../shared/format/date'
import { useDebounced } from '../../../shared/hooks/useDebounced'
import { QueryView } from '../../../shared/ui/QueryView'
import { Empty } from '../../../shared/ui/states'
import { displayPhone } from '../application/phone'
import { usePeopleList } from './queries'
import { servicePath } from '../../../shared/routes'

export function PeopleListPage() {
  const [params, setParams] = useSearchParams()
  const archived = params.get('archived') === '1'
  const [text, setText] = useState(params.get('q') ?? '')
  const q = useDebounced(text.trim(), 250)
  const query = usePeopleList(q, archived)

  // Keep the search in the address, so back/forward and reloads keep it.
  useEffect(() => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (q) next.set('q', q)
        else next.delete('q')
        return next
      },
      { replace: true },
    )
  }, [q, setParams])

  return (
    <section className="section">
      <div className="section__toolbar">
        <h2>Люди</h2>
        <Link className="button" to={servicePath('/people/new')}>
          Додати людину
        </Link>
      </div>
      <div className="filters">
        <input
          type="search"
          aria-label="Пошук людей"
          placeholder="Ім'я або телефон"
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
        <label className="filters__toggle">
          <input
            type="checkbox"
            checked={archived}
            onChange={(e) =>
              setParams((prev) => {
                const next = new URLSearchParams(prev)
                if (e.target.checked) next.set('archived', '1')
                else next.delete('archived')
                return next
              })
            }
          />
          Архів
        </label>
      </div>
      <QueryView query={query}>
        {(data) => {
          const people = data.pages.flatMap((p) => p.items)
          if (people.length === 0) {
            return (
              <Empty>
                {q
                  ? 'Нікого не знайдено.'
                  : archived
                    ? 'В архіві нікого немає.'
                    : 'Ще немає жодної людини.'}
              </Empty>
            )
          }
          return (
            <>
              <ul aria-label="Люди" className="people-list">
                {people.map((p) => (
                  <li key={p.id}>
                    <Link to={servicePath(`/people/${p.id}`)}>
                      <span className="people-list__name">{p.fullName}</span>
                      {p.phone && (
                        <span className="people-list__phone">{displayPhone(p.phone)}</span>
                      )}
                      <span className="people-list__visit">
                        Останній візит: {p.lastVisitDate ? formatDate(p.lastVisitDate) : '—'}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
              {query.hasNextPage && (
                <LoadMore
                  loading={query.isFetchingNextPage}
                  onLoad={() => void query.fetchNextPage()}
                />
              )}
            </>
          )
        }}
      </QueryView>
    </section>
  )
}

/** A button that also fires when scrolled into view (infinite list). */
function LoadMore({ loading, onLoad }: { loading: boolean; onLoad: () => void }) {
  const ref = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const el = ref.current
    if (!el || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting) && !loading) onLoad()
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [loading, onLoad])
  return (
    <button ref={ref} type="button" onClick={onLoad} disabled={loading}>
      Завантажити ще
    </button>
  )
}
