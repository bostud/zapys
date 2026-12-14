import { Route, Routes, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { QueryView } from '../../../shared/ui/QueryView'
import { PeopleListPage } from './PeopleListPage'
import { PersonForm } from './PersonForm'
import { PersonNotFound, PersonPage } from './PersonPage'
import { usePerson, useSavePerson } from './queries'
import { servicePath } from '../../../shared/routes'

/** The «Люди» section: /people, /people/new, /people/:id, /people/:id/edit. */
export function PeopleSection() {
  return (
    <Routes>
      <Route index element={<PeopleListPage />} />
      <Route path="new" element={<NewPerson />} />
      <Route path=":id" element={<PersonPage />} />
      <Route path=":id/edit" element={<EditPerson />} />
    </Routes>
  )
}

function NewPerson() {
  const navigate = useNavigate()
  const save = useSavePerson()
  return (
    <section className="section">
      <h2>Нова людина</h2>
      <PersonForm
        onSubmit={save.mutateAsync}
        onSaved={(p) => navigate(servicePath(`/people/${p.id}`))}
      />
    </section>
  )
}

function EditPerson() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const query = usePerson(id)
  const save = useSavePerson(id)
  if (query.error instanceof ApiError && query.error.status === 404) return <PersonNotFound />
  return (
    <QueryView query={query}>
      {(p) => (
        <section className="section">
          <h2>Редагування: {p.fullName}</h2>
          <PersonForm
            key={p.id}
            initial={{
              id: p.id,
              fullName: p.fullName,
              phone: p.phone,
              socialLinks: p.socialLinks.map((l) => l.url),
              referredBy: p.referredBy,
            }}
            onSubmit={save.mutateAsync}
            onSaved={() => navigate(servicePath(`/people/${p.id}`))}
          />
        </section>
      )}
    </QueryView>
  )
}
