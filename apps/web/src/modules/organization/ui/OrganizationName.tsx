import { Link } from 'react-router'
import { useOrganizationContext } from './organizationContext'
import { servicePath } from '../../../shared/routes'

/** The workspace title in the shell header, linking to the home page. */
export function OrganizationName() {
  const { state } = useOrganizationContext()
  if (state.kind !== 'ready') return null
  return (
    <Link to={servicePath()} className="org-name" title="На головну">
      {state.organization.name}
    </Link>
  )
}
