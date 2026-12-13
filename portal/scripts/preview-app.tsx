import { createRoot } from 'react-dom/client'
import { Marketing } from '../src/Marketing'
import { Portal } from '../src/Portal'
import { isPage } from '../src/shared'
import { location } from './preview-router'

const root = createRoot(document.getElementById('root')!)
const show = () => {
  const path = location.pathname
  root.render(isPage(path) ? <Marketing key={path} path={path} /> : <Portal key={path} path={path} />)
  requestAnimationFrame(() =>
    requestAnimationFrame(() => {
      if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView()
      else window.scrollTo({ top: 0, behavior: 'instant' })
    }),
  )
}
document.addEventListener('click', (e) => {
  if (!(e.target instanceof Element)) return
  const link = e.target.closest('a')?.getAttribute('href')
  if (!link || (!link.startsWith('/') && !link.startsWith('#'))) return
  e.preventDefault()
  if (link === '/install.sh' || link === '/install.ps1') {
    window.alert('Installer files are supplied separately by the agid release service.')
    return
  }
  location.assign(link.startsWith('#') ? location.pathname + link : link)
})
window.addEventListener('hashchange', show)
show()
