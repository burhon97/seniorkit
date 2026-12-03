import { NavLink } from 'react-router'
import { docs } from '@/entities/doc'
import { paths } from '@/shared/routes'
import './docs-nav.css'

export function DocsNav() {
  return (
    <nav aria-label="Documentation" className="sk-docs-nav">
      <ul>
        {docs.map((d) => (
          <li key={d.slug}>
            <NavLink to={paths.doc(d.slug)}>{d.title}</NavLink>
          </li>
        ))}
      </ul>
    </nav>
  )
}
