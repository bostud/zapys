import type { ReactNode } from 'react'
import { PeopleSection } from '../../modules/people/ui/PeopleSection'
import {
  CalendarIcon,
  ExpensesIcon,
  FinanceIcon,
  HomeIcon,
  PeopleIcon,
  SalesIcon,
  ServicesIcon,
  StorageIcon,
} from './icons'
import { Calendar, Expenses, Finance, Sales, Services, Storage } from './OrganizationSections'

export type Section = {
  id: string
  /** Route path inside the workspace; links add the `/service` prefix. */
  path: string
  title: string
  icon: () => ReactNode
  element: ReactNode
}

/** Workspace sections in navigation order (workspace spec). */
export const sections: Section[] = [
  {
    id: 'calendar',
    path: '/calendar',
    title: 'Календар',
    icon: CalendarIcon,
    element: <Calendar />,
  },
  {
    id: 'people',
    path: '/people',
    title: 'Люди',
    icon: PeopleIcon,
    element: <PeopleSection />,
  },
  {
    id: 'services',
    path: '/services',
    title: 'Послуги',
    icon: ServicesIcon,
    element: <Services />,
  },
  {
    id: 'storage',
    path: '/storage',
    title: 'Склад',
    icon: StorageIcon,
    element: <Storage />,
  },
  {
    id: 'sales',
    path: '/sales',
    title: 'Продажі',
    icon: SalesIcon,
    element: <Sales />,
  },
  {
    id: 'expenses',
    path: '/expenses',
    title: 'Витрати',
    icon: ExpensesIcon,
    element: <Expenses />,
  },
  {
    id: 'finance',
    path: '/finance',
    title: 'Фінанси',
    icon: FinanceIcon,
    element: <Finance />,
  },
]

export type NavItem = Pick<Section, 'id' | 'path' | 'title' | 'icon'>

/** Navigation: the home page first, then the sections (workspace spec). */
export const navItems: NavItem[] = [
  { id: 'home', path: '', title: 'Головна', icon: HomeIcon },
  ...sections,
]
