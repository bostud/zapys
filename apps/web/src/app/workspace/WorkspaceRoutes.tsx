import { Navigate, Route, Routes } from 'react-router'
import type { OrganizationApi } from '../../modules/organization/application/ports'
import { OrganizationSettingsPage } from '../../modules/organization/ui/OrganizationSettingsPage'
import { DEFAULT_SECTION_PATH, sections } from './sections'
import { NotFound, WorkspaceLayout } from './WorkspaceLayout'

export function WorkspaceRoutes({ organizationApi }: { organizationApi: OrganizationApi }) {
  return (
    <Routes>
      <Route element={<WorkspaceLayout />}>
        <Route index element={<Navigate to={DEFAULT_SECTION_PATH} replace />} />
        {sections.map((s) => (
          <Route key={s.id} path={`${s.path}/*`} element={s.element} />
        ))}
        <Route path="/settings" element={<OrganizationSettingsPage api={organizationApi} />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}
