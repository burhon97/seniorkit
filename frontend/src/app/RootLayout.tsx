import { useEffect } from 'react'
import { Outlet, useLocation } from 'react-router'
import { AppFooter } from '@/widgets/app-footer'
import { AppHeader } from '@/widgets/app-header'

/**
 * Docs scrolling: a URL with #heading scrolls to that heading, any other new page
 * starts at the top. The router renders a doc only after it has loaded, so the
 * heading exists when this runs, also on a first visit to a deep link.
 */
function useScrollToHash() {
  const { pathname, hash } = useLocation()
  useEffect(() => {
    const target = hash.length > 1 ? document.getElementById(decodeURIComponent(hash.slice(1))) : null
    if (target) target.scrollIntoView()
    else window.scrollTo(0, 0)
  }, [pathname, hash])
}

export function RootLayout() {
  useScrollToHash()
  return (
    <>
      <AppHeader />
      <Outlet />
      <AppFooter />
    </>
  )
}
