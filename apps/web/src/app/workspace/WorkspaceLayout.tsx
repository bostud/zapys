import type { ReactNode } from 'react'
import { Link, NavLink, Outlet } from 'react-router'
import { servicePath } from '../../shared/routes'
import { navItems } from './sections'

/** Section routes inside the workspace frame. */
export function WorkspaceLayout() {
  return (
    <WorkspaceFrame>
      <Outlet />
    </WorkspaceFrame>
  )
}

/** Navigation (a bottom tab bar on phones, a sidebar on wider screens) and content. */
export function WorkspaceFrame({ children }: { children: ReactNode }) {
  return (
    <div className="workspace">
      <nav className="workspace__nav" aria-label="Розділи">
        {navItems.map(({ id, path, title, icon: Icon }) => (
          <NavLink key={id} to={servicePath(path)} end={path === ''} className="workspace__link">
            <Icon />
            <span>{title}</span>
          </NavLink>
        ))}
      </nav>
      <div className="workspace__content">{children}</div>
    </div>
  )
}

export function NotFound() {
  return (
    <section className="section">
      <h2>Сторінку не знайдено</h2>
      <p>Такої адреси немає в робочому просторі.</p>
      <Link to={servicePath()}>На головну</Link>
    </section>
  )
}
