import { useLoaderData } from 'react-router'
import { resolveDocHref } from '@/entities/doc'
import { repo } from '@/shared/routes'
import { Markdown } from '@/shared/ui'
import { DocsNav } from '@/widgets/docs-nav'
import type { DocData } from '../api/loader'
import './docs.css'

export function DocPage() {
  const { doc, source } = useLoaderData<DocData>()
  return (
    <div className="sk-docs">
      <aside className="sk-docs__aside">
        <DocsNav />
      </aside>
      <main id="main" className="sk-docs__main">
        <title>{`${doc.title} · SeniorKit docs`}</title>
        <meta name="description" content={doc.summary} />
        <Markdown source={source} resolveHref={(href) => resolveDocHref(doc.path, href)} />
        <p className="sk-docs__edit">
          <a href={repo.file(doc.path)} rel="noopener noreferrer" target="_blank">
            Edit this page on GitHub
          </a>
        </p>
      </main>
    </div>
  )
}
