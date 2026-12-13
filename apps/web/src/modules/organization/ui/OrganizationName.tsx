import { Link } from 'react-router'
import { useOrganizationContext } from './organizationContext'

/** The workspace title in the shell header, linking to its settings. */
export function OrganizationName() {
  const { state } = useOrganizationContext()
  if (state.kind !== 'ready') return null
  return (
    <Link to="/settings" className="org-name" title="Налаштування організації">
      {state.organization.name}
    </Link>
  )
}
