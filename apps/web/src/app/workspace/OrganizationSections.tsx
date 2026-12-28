// Sections that need the organization's settings (time zone) as props.
import { lazy, Suspense } from 'react'
import { ExpensesSection } from '../../modules/expenses/ui/ExpensesSection'
import { FinancePage } from '../../modules/finance/ui/FinancePage'
import { useOrganization } from '../../modules/organization/ui/organizationContext'
import { SalesSection } from '../../modules/sales/ui/SalesSection'
import { ServicesSection } from '../../modules/services/ui/ServicesSection'
import { StorageSection } from '../../modules/storage/ui/StorageSection'
import { Loading } from '../../shared/ui/states'

// The calendar library is large: load it with the section.
const CalendarSection = lazy(() =>
  import('../../modules/calendar/ui/CalendarSection').then((m) => ({ default: m.CalendarSection })),
)

export function Calendar() {
  const { organization } = useOrganization()
  return (
    <Suspense fallback={<Loading />}>
      <CalendarSection tz={organization.timezone} />
    </Suspense>
  )
}

export function Services() {
  const { organization } = useOrganization()
  return <ServicesSection tz={organization.timezone} />
}

export function Storage() {
  const { organization } = useOrganization()
  return <StorageSection tz={organization.timezone} />
}

export function Sales() {
  const { organization } = useOrganization()
  return <SalesSection tz={organization.timezone} />
}

export function Expenses() {
  const { organization } = useOrganization()
  return <ExpensesSection tz={organization.timezone} />
}

export function Finance() {
  const { organization } = useOrganization()
  return <FinancePage tz={organization.timezone} />
}
