import type { ReactNode } from 'react'
import { Link, NavLink, Outlet } from 'react-router'
import { DEFAULT_SECTION_PATH, sections } from './sections'

/** Section routes inside the workspace frame. */
export function WorkspaceLayout() {
  return (
    <WorkspaceFrame>
      <Outlet />
    </WorkspaceFrame>
  )
}

/** Section navigation (bottom on phones, side on wider screens) and content. */
export function WorkspaceFrame({ children }: { children: ReactNode }) {
  return (
    <div className="workspace">
      <nav className="workspace__nav" aria-label="Розділи">
        {sections.map(({ id, path, title, icon: Icon }) => (
          <NavLink key={id} to={path} className="workspace__link">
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
      <Link to={DEFAULT_SECTION_PATH}>До календаря</Link>
    </section>
  )
}
