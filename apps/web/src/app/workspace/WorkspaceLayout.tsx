import { type ReactNode, useEffect, useRef } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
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
  const { pathname } = useLocation()
  const nav = useRef<HTMLElement>(null)
  // On a narrow phone the bar scrolls sideways: keep the current section in view.
  useEffect(() => {
    const bar = nav.current
    const link = bar?.querySelector<HTMLElement>('[aria-current="page"]')
    if (bar && link) bar.scrollLeft = link.offsetLeft - (bar.clientWidth - link.offsetWidth) / 2
  }, [pathname])

  return (
    <div className="workspace">
      <nav ref={nav} className="workspace__nav" aria-label="Розділи">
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
