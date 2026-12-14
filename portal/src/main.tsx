import type { ReactNode } from 'react'
import { createRoot, hydrateRoot } from 'react-dom/client'
import { Marketing, NotFound } from './Marketing'
import { isDoc } from './docs/registry'
import { accountPaths, docTitle, isPage, movedDoc, notFoundTitle, pageTitle, portalTitle } from './shared'
import { docUrl } from './ui'
import './base.css'
import './marketing.css'
import './flow.css'
import './docs.css'

const path = location.pathname.replace(/\/+$/, '') || '/'
const root = document.getElementById('root')!
// Site pages, docs pages and the not-found page are prerendered (scripts/prerender.tsx), so they hydrate.
const show = (page: ReactNode) =>
  root.hasChildNodes() ? hydrateRoot(root, page) : createRoot(root).render(page)
const moved = movedDoc(path)
if (location.hostname.startsWith('docs.')) {
  if (isDoc(path)) {
    // The docs are a bundle of their own, so the site's pages don't load them; the page is already on
    // screen, prerendered, while it loads.
    document.title = docTitle(path)
    import('./DocsSite').then(({ DocsPage }) => show(<DocsPage path={path} />))
  } else {
    document.title = notFoundTitle
    show(<NotFound />)
  }
} else if (isPage(path)) {
  document.title = pageTitle(path)
  show(<Marketing path={path} />)
} else if (accountPaths.includes(path)) {
  document.title = portalTitle
  import('./Portal').then(({ PortalApp }) => createRoot(root).render(<PortalApp />))
} else if (moved) {
  // The Worker sends these to the docs host before a page loads; this does the same in development.
  location.replace(docUrl(moved) + location.search + location.hash)
} else {
  document.title = notFoundTitle
  show(<NotFound />)
}
