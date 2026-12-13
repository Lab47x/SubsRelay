import { createRoot, hydrateRoot } from 'react-dom/client'
import { Marketing } from './Marketing'
import { accountPaths, isPage, pages } from './shared'
import './base.css'
import './marketing.css'
import './flow.css'

const path = location.pathname.replace(/\/+$/, '') || '/'
const root = document.getElementById('root')!
if (isPage(path)) {
  document.title = path === '/' ? 'SubsRelay — ' + pages[path] : pages[path] + ' · SubsRelay'
  const page = <Marketing path={path} />
  if (root.hasChildNodes()) hydrateRoot(root, page)
  else createRoot(root).render(page)
} else if (accountPaths.includes(path)) {
  document.title = 'Customer portal · SubsRelay'
  import('./Portal').then(({ Portal }) => createRoot(root).render(<Portal path={path} />))
} else {
  createRoot(root).render(
    <main className="narrow centered page stack">
      <h1>Page not found</h1>
      <a className="button" href="/">
        Back to SubsRelay
      </a>
    </main>,
  )
}
