import type { ReactNode } from 'react'
import { createRoot, hydrateRoot } from 'react-dom/client'
import { Marketing, NotFound } from './Marketing'
import { accountPaths, isPage, notFoundTitle, pageTitle, portalTitle } from './shared'
import './base.css'
import './marketing.css'
import './flow.css'
import './docs.css'

const path = location.pathname.replace(/\/+$/, '') || '/'
const root = document.getElementById('root')!
// Site pages and the not-found page are prerendered (scripts/prerender.tsx), so they hydrate.
const show = (page: ReactNode) =>
  root.hasChildNodes() ? hydrateRoot(root, page) : createRoot(root).render(page)
if (isPage(path)) {
  document.title = pageTitle(path)
  show(<Marketing path={path} />)
} else if (accountPaths.includes(path)) {
  document.title = portalTitle
  import('./Portal').then(({ PortalApp }) => createRoot(root).render(<PortalApp />))
} else {
  document.title = notFoundTitle
  show(<NotFound />)
}
