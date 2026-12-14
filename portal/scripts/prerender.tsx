import { mkdir, readdir, readFile, writeFile } from 'node:fs/promises'
import { dirname } from 'node:path'
import { renderToString } from 'react-dom/server'
import { DocsPage } from '../src/DocsSite'
import { Marketing, NotFound } from '../src/Marketing'
import { docPaths, docs } from '../src/docs/registry'
import {
  descriptions,
  docTitle,
  notFoundTitle,
  pages,
  pageTitle,
  portalTitle,
  sites,
  type PagePath,
} from '../src/shared'

const html = await readFile('dist/index.html', 'utf8')
const attr = (value: string) =>
  value.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;')

// main.tsx loads the docs' own bundle on the docs host. Its pages ask for it up front, so it arrives
// alongside the main bundle instead of after it.
const docsBundles = (await readdir('dist/assets')).filter((f) => /^DocsSite-[\w-]+\.js$/.test(f))
if (docsBundles.length !== 1) throw new Error('expected one DocsSite bundle, found ' + docsBundles.length)
const docsPreload = `<link rel="modulepreload" crossorigin href="/assets/${docsBundles[0]}">`

// Fills in one page's head: title, description, and for public pages the canonical address and the
// link-preview tags; pages that search engines should skip get noindex instead. head.extra goes in as is.
function page(head: { title: string; description: string; url?: string; extra?: string }, markup = '') {
  const tags = head.url
    ? [
        `<link rel="canonical" href="${attr(head.url)}">`,
        '<meta property="og:type" content="website">',
        '<meta property="og:site_name" content="SubsRelay">',
        `<meta property="og:title" content="${attr(head.title)}">`,
        `<meta property="og:description" content="${attr(head.description)}">`,
        `<meta property="og:url" content="${attr(head.url)}">`,
        `<meta property="og:image" content="${sites.web}/brand/social.png">`,
        '<meta property="og:image:width" content="1200">',
        '<meta property="og:image:height" content="630">',
        '<meta property="og:image:alt" content="SubsRelay: one API for your AI subscriptions">',
        '<meta name="twitter:card" content="summary_large_image">',
      ]
    : ['<meta name="robots" content="noindex">']
  const description = `<meta name="description" content="${attr(head.description)}" />`
  const output = html
    .replace('<div id="root"></div>', () => '<div id="root">' + markup + '</div>')
    .replace(/<title>.*?<\/title>/, () => '<title>' + attr(head.title) + '</title>')
    .replace(/<meta\s+name="description"\s+content="[^"]*"\s*\/>/, () => description)
    .replace('</head>', () => tags.join('') + (head.extra ?? '') + '</head>')
  if (!output.includes(description)) throw new Error('index.html has no description meta to replace')
  return output
}

// The portal's shell, rendered in the browser.
await writeFile(
  'dist/app.html',
  page({
    title: portalTitle,
    description: 'Sign in to your SubsRelay account to link machines and manage your plan.',
  }),
)
await writeFile(
  'dist/404.html',
  page({ title: notFoundTitle, description: 'This page isn’t on SubsRelay.' }, renderToString(<NotFound />)),
)
for (const path of Object.keys(pages) as PagePath[]) {
  const output = page(
    { title: pageTitle(path), description: descriptions[path], url: sites.web + path },
    renderToString(<Marketing path={path} />),
  )
  await writeFile('dist' + (path === '/' ? '/index' : path) + '.html', output)
}
// The docs host's pages: its home is docs.html, and a page such as /quickstart is docs/quickstart.html.
for (const path of docPaths) {
  const output = page(
    {
      title: docTitle(path),
      description: docs[path].description,
      url: sites.docs + path,
      extra: docsPreload,
    },
    renderToString(<DocsPage path={path} />),
  )
  const file = 'dist/docs' + (path === '/' ? '' : path) + '.html'
  await mkdir(dirname(file), { recursive: true })
  await writeFile(file, output)
}
const sitemap = (origin: string, paths: string[]) =>
  '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">' +
  paths.map((p) => '<url><loc>' + origin + p + '</loc></url>').join('') +
  '</urlset>'
await writeFile('dist/sitemap.xml', sitemap(sites.web, Object.keys(pages)))
await writeFile('dist/docs-sitemap.xml', sitemap(sites.docs, docPaths))
