import { isRelativeHref, isSafeHref } from '@/shared/lib'
import { paths, repo } from '@/shared/routes'
import type { ResolvedHref } from '@/shared/ui'
import { findDocByPath } from '../model/registry'

/** Joins a relative path onto a directory, resolving `.` and `..`. Null if it leaves the repository. */
export function joinRepoPath(dir: string, rel: string): string | null {
  const parts = dir === '' ? [] : dir.split('/')
  for (const part of rel.split('/')) {
    if (part === '..') {
      if (parts.length === 0) return null
      parts.pop()
    } else if (part !== '.' && part !== '') parts.push(part)
  }
  const joined = parts.join('/')
  return rel.endsWith('/') && joined !== '' ? `${joined}/` : joined
}

/**
 * Where a link written in the repository file `from` should go on the site: a
 * doc the site shows stays on the site, any other repository file opens on
 * GitHub, and in-page anchors and web links stay as they are.
 */
export function resolveDocHref(from: string, href: string): ResolvedHref {
  if (href.startsWith('#') || /^https?:\/\//i.test(href)) return { href }
  if (!isRelativeHref(href)) return isSafeHref(href) ? { href: repo.file(href.slice(1)) } : null
  const hashAt = href.indexOf('#')
  const path = hashAt === -1 ? href : href.slice(0, hashAt)
  const hash = hashAt === -1 ? '' : href.slice(hashAt)
  const dir = from.includes('/') ? from.slice(0, from.lastIndexOf('/')) : ''
  const target = joinRepoPath(dir, path)
  if (target === null) return null
  const doc = findDocByPath(target)
  return doc ? { to: paths.doc(doc.slug) + hash } : { href: repo.file(target) + hash }
}
