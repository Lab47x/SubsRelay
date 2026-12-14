// The documentation's frame: a sidebar of every page grouped as in registry.ts, with a filter; the
// page itself with its breadcrumb and previous/next links; and "On this page", built from the
// page's section headings.
import { Fragment, useEffect, useRef, useState, type ReactNode } from 'react'
import { ArrowLeft, ArrowRight, Menu, Search, X } from 'lucide-react'
import { integrationCategories } from './integrationList'
import { doc, docGroups, docPaths, heading, navLabel, type DocPath } from './registry'
import { content } from './pages'

// Older docs linked to sections by hash: the single-page docs at subsrelay.com/docs (the site now sends
// it to this host's home, keeping the hash), then one integrations page.
// Send those links to the page that now holds them.
const integrationSections: Record<string, string> = {
  n8n: '/integrations/n8n',
  agents: '/integrations#coding',
  scripts: '/integrations#sdks',
  local: '/providers/local-models',
  cloud: '/network#cloud',
}
const moved: Partial<Record<DocPath, Record<string, string>>> = {
  '/': {
    connect: '/quickstart#connect',
    keys: '/quickstart#key',
    apps: '/quickstart#request',
    ...integrationSections,
  },
  '/integrations': integrationSections,
}
const categoryLabel = (id: string) => integrationCategories.find((c) => c.id === id)?.label ?? ''

function Sidebar({ path, open, close }: { path: DocPath; open: boolean; close: () => void }) {
  const [query, setQuery] = useState('')
  const q = query.trim().toLowerCase()
  const matches = (p: DocPath) => !q || (doc(p).title + ' ' + doc(p).description).toLowerCase().includes(q)
  // Integration guides are many, so they're listed while one is open or while filtering.
  const guides = !!doc(path).category || !!q
  const shown = docPaths.filter((p) => matches(p) && (guides || !doc(p).category))
  // The sidebar scrolls on its own; bring the current page into view when it's further down.
  const nav = useRef<HTMLElement>(null)
  useEffect(() => {
    const el = nav.current,
      current = el?.querySelector<HTMLElement>('[aria-current="page"]')
    if (!el || !current) return
    const top = current.getBoundingClientRect().top - el.getBoundingClientRect().top + el.scrollTop
    if (top + current.offsetHeight > el.scrollTop + el.clientHeight) el.scrollTop = top - el.clientHeight / 3
  }, [path])
  return (
    <nav ref={nav} aria-label="Documentation" className={'docs-nav' + (open ? ' open' : '')} id="docs-nav">
      <label className="docs-search">
        <Search size={16} aria-hidden="true" />
        <input
          type="search"
          placeholder="Filter pages"
          aria-label="Filter documentation pages"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
      </label>
      {docGroups.map((group) => {
        const items = shown.filter((p) => doc(p).group === group)
        if (!items.length) return null
        return (
          <div key={group} className="docs-group">
            <strong>{group}</strong>
            {items.map((p, i) => {
              const category = doc(p).category
              return (
                <Fragment key={p}>
                  {category && (i === 0 || doc(items[i - 1]).category !== category) && (
                    <span className="docs-subgroup">{categoryLabel(category)}</span>
                  )}
                  <a href={p} aria-current={p === path ? 'page' : undefined} onClick={close}>
                    {navLabel(p)}
                  </a>
                </Fragment>
              )
            })}
          </div>
        )
      })}
      {!shown.length && <p className="docs-empty">No page matches “{query}”.</p>}
    </nav>
  )
}

// "On this page": the article's section headings and numbered steps, with the one in view marked.
function Contents({ path }: { path: DocPath }) {
  const [items, setItems] = useState<{ id: string; text: string }[]>([])
  const [current, setCurrent] = useState('')
  useEffect(() => {
    const headings = [
      ...document.querySelectorAll<HTMLElement>('.docs-article h2[id], .steps-list > li > h3[id]'),
    ]
    setItems(headings.map((h) => ({ id: h.id, text: h.firstChild?.textContent ?? h.textContent ?? '' })))
    if (!('IntersectionObserver' in window)) return
    const seen = new Set<string>()
    const watch = new IntersectionObserver(
      (entries) => {
        for (const e of entries) e.isIntersecting ? seen.add(e.target.id) : seen.delete(e.target.id)
        const first = headings.find((h) => seen.has(h.id))
        if (first) setCurrent(first.id)
      },
      { rootMargin: '0px 0px -65% 0px' },
    )
    headings.forEach((h) => watch.observe(h))
    return () => watch.disconnect()
  }, [path])
  if (items.length < 2) return <div className="docs-toc" />
  return (
    <nav className="docs-toc" aria-label="On this page">
      <strong>On this page</strong>
      {items.map((item) => (
        <a key={item.id} href={'#' + item.id} aria-current={item.id === current ? 'location' : undefined}>
          {item.text}
        </a>
      ))}
    </nav>
  )
}

function Pager({ path }: { path: DocPath }) {
  const i = docPaths.indexOf(path)
  const prev = docPaths[i - 1],
    next = docPaths[i + 1]
  return (
    <nav className="docs-pager" aria-label="Previous and next pages">
      {prev ? (
        <a href={prev}>
          <small>
            <ArrowLeft size={14} /> Previous
          </small>
          {navLabel(prev)}
        </a>
      ) : (
        <span />
      )}
      {next && (
        <a href={next} className="next">
          <small>
            Next <ArrowRight size={14} />
          </small>
          {navLabel(next)}
        </a>
      )}
    </nav>
  )
}

export function Docs({ path }: { path: DocPath }) {
  const [open, setOpen] = useState(false)
  useEffect(() => {
    const to = moved[path]?.[location.hash.slice(1)]
    if (to) location.replace(to)
  }, [path])
  const Page = content[path]
  const page = doc(path)
  return (
    <div className="wrap docs">
      <button
        type="button"
        className="docs-menu"
        aria-controls="docs-nav"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {open ? <X size={18} /> : <Menu size={18} />}
        <span>
          <small>Docs menu</small>
          {page.title}
        </span>
      </button>
      <Sidebar path={path} open={open} close={() => setOpen(false)} />
      <article className="docs-article prose">
        <div className="crumbs">
          <a href="/">Docs</a>
          <span aria-hidden="true">/</span>
          {page.category ? (
            <>
              <a href="/integrations">{page.group}</a>
              <span aria-hidden="true">/</span>
              {categoryLabel(page.category)}
            </>
          ) : (
            page.group
          )}
        </div>
        <h1>{heading(path)}</h1>
        <Page />
        <Pager path={path} />
      </article>
      <Contents path={path} />
    </div>
  )
}

export type DocContent = Record<DocPath, () => ReactNode>
