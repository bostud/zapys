import { Link, Route, Routes, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { QueryView } from '../../../shared/ui/QueryView'
import { ServiceForm } from './ServiceForm'
import { ServicesPage } from './ServicesPage'
import { useSaveService, useService, useSetActive } from './queries'
import { servicePath } from '../../../shared/routes'

type Props = { tz: string; now?: Date }

/** The «Послуги» section: /services, /services/new, /services/:id/edit. */
export function ServicesSection({ tz, now }: Props) {
  return (
    <Routes>
      <Route index element={<ServicesPage tz={tz} now={now} />} />
      <Route path="new" element={<NewService />} />
      <Route path=":id/edit" element={<EditService />} />
    </Routes>
  )
}

function NewService() {
  const navigate = useNavigate()
  const save = useSaveService()
  return (
    <section className="section">
      <p>
        <Link to={servicePath('/services')}>← Послуги</Link>
      </p>
      <h2>Нова послуга</h2>
      <ServiceForm onSubmit={save.mutateAsync} onSaved={() => navigate(servicePath('/services'))} />
    </section>
  )
}

function EditService() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const query = useService(id)
  const save = useSaveService(id)
  const setActive = useSetActive(id)
  if (query.error instanceof ApiError && query.error.status === 404) return <ServiceNotFound />
  return (
    <QueryView query={query}>
      {(s) => (
        <section className="section">
          <p>
            <Link to={servicePath('/services')}>← Послуги</Link>
          </p>
          <div className="section__toolbar">
            <h2>{s.name}</h2>
            {!s.active && <span className="badge">неактивна</span>}
          </div>
          <ServiceForm
            key={s.id}
            initial={s}
            onSubmit={save.mutateAsync}
            onSaved={() => navigate(servicePath('/services'))}
          />
          {!s.active && <p>Неактивна послуга не пропонується для нових записів.</p>}
          <button
            type="button"
            disabled={setActive.isPending}
            onClick={() => setActive.mutate(!s.active)}
          >
            {s.active ? 'Деактивувати' : 'Активувати'}
          </button>
          {setActive.isError && (
            <p role="alert" className="field-error">
              Не вдалося змінити статус. Спробуйте ще раз.
            </p>
          )}
        </section>
      )}
    </QueryView>
  )
}

function ServiceNotFound() {
  return (
    <section className="section">
      <h2>Послугу не знайдено</h2>
      <Link to={servicePath('/services')}>До списку послуг</Link>
    </section>
  )
}
