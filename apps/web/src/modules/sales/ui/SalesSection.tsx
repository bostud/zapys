import { Link, Route, Routes, useNavigate } from 'react-router'
import { useCreateSale } from './queries'
import { SaleForm } from './SaleForm'
import { SalePage } from './SalePage'
import { SalesPage } from './SalesPage'
import { servicePath } from '../../../shared/routes'

type Props = { tz: string; now?: Date }

/** The «Продажі» section: /sales, /sales/new and /sales/:id. */
export function SalesSection({ tz, now }: Props) {
  return (
    <Routes>
      <Route index element={<SalesPage tz={tz} now={now} />} />
      <Route path="new" element={<NewSale tz={tz} now={now} />} />
      <Route path=":id" element={<SalePage />} />
    </Routes>
  )
}

function NewSale({ tz, now }: Props) {
  const navigate = useNavigate()
  const create = useCreateSale()
  return (
    <section className="section">
      <p>
        <Link to={servicePath('/sales')}>← Продажі</Link>
      </p>
      <h2>Новий продаж</h2>
      <SaleForm
        tz={tz}
        now={now}
        onSubmit={create.mutateAsync}
        onSaved={(sale) => navigate(servicePath(`/sales/${sale.id}`))}
      />
    </section>
  )
}
