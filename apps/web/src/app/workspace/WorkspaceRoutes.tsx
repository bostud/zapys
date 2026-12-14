import { Link, Outlet, Route, Routes } from 'react-router'
import type { OrganizationApi } from '../../modules/organization/application/ports'
import { OrganizationSettingsPage } from '../../modules/organization/ui/OrganizationSettingsPage'
import { useOrganization } from '../../modules/organization/ui/organizationContext'
import { servicePath } from '../../shared/routes'
import { HomePage } from './HomePage'
import { sections } from './sections'
import { NotFound, WorkspaceLayout } from './WorkspaceLayout'

export function WorkspaceRoutes({ organizationApi }: { organizationApi: OrganizationApi }) {
  return (
    <Routes>
      <Route element={<WorkspaceLayout />}>
        <Route index element={<Home />} />
        <Route element={<ModulePage />}>
          {sections.map((s) => (
            <Route key={s.id} path={`${s.path}/*`} element={s.element} />
          ))}
        </Route>
        <Route path="/settings" element={<OrganizationSettingsPage api={organizationApi} />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}

/**
 * A module page: on phones and tablets it starts with «← Головна» (the side
 * navigation is out of sight there); wider screens hide it in CSS.
 */
function ModulePage() {
  return (
    <>
      <Link className="back-home" to={servicePath()}>
        ← Головна
      </Link>
      <Outlet />
    </>
  )
}

function Home() {
  const { organization } = useOrganization()
  return <HomePage tz={organization.timezone} />
}
