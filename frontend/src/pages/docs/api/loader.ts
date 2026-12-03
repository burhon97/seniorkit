import type { LoaderFunctionArgs } from 'react-router'
import { findDoc, type DocMeta } from '@/entities/doc'

export type DocData = { doc: DocMeta; source: string }

/** Loads the doc's Markdown before the page renders, so anchors exist when the router scrolls to them. */
export async function docLoader({ params }: LoaderFunctionArgs): Promise<DocData> {
  const doc = findDoc(params.slug ?? '')
  // React Router's way to send a 404 to the route's error element.
  // eslint-disable-next-line @typescript-eslint/only-throw-error
  if (!doc) throw new Response('Not found', { status: 404 })
  return { doc, source: await doc.load() }
}
