import { Link, Route, Routes, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../shared/api/client'
import { QueryView } from '../../../shared/ui/QueryView'
import { ItemForm } from './ItemForm'
import { ItemNotFound, ItemPage } from './ItemPage'
import { ReceiptPage, WriteOffPage } from './MovementForms'
import { useItem, useSaveItem } from './queries'
import { StoragePage } from './StoragePage'
import { servicePath } from '../../../shared/routes'

type Props = { tz: string; now?: Date }

/**
 * The «Склад» section: /storage, /storage/new, /storage/:id and its
 * /edit, /receipt and /write-off forms.
 */
export function StorageSection({ tz, now }: Props) {
  return (
    <Routes>
      <Route index element={<StoragePage tz={tz} now={now} />} />
      <Route path="new" element={<NewItem />} />
      <Route path=":id" element={<ItemPage />} />
      <Route path=":id/edit" element={<EditItem />} />
      <Route path=":id/receipt" element={<ReceiptPage />} />
      <Route path=":id/write-off" element={<WriteOffPage />} />
    </Routes>
  )
}

function NewItem() {
  const navigate = useNavigate()
  const save = useSaveItem()
  return (
    <section className="section">
      <p>
        <Link to={servicePath('/storage')}>← Склад</Link>
      </p>
      <h2>Новий товар</h2>
      <ItemForm
        onSubmit={save.mutateAsync}
        onSaved={(it) => navigate(servicePath(`/storage/${it.id}`))}
      />
    </section>
  )
}

function EditItem() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const query = useItem(id)
  const save = useSaveItem(id)
  if (query.error instanceof ApiError && query.error.status === 404) return <ItemNotFound />
  return (
    <QueryView query={query}>
      {(item) => (
        <section className="section">
          <p>
            <Link to={servicePath(`/storage/${id}`)}>← {item.name}</Link>
          </p>
          <h2>Редагування: {item.name}</h2>
          <ItemForm
            key={item.id}
            initial={item}
            onSubmit={save.mutateAsync}
            onSaved={() => navigate(servicePath(`/storage/${id}`))}
          />
        </section>
      )}
    </QueryView>
  )
}
