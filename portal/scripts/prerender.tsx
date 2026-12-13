import { readFile, writeFile } from 'node:fs/promises'
import { renderToString } from 'react-dom/server'
import { Marketing } from '../src/Marketing'
import { pages } from '../src/shared'

const html = await readFile('dist/index.html', 'utf8')
await writeFile('dist/app.html', html.replace('<head>', '<head><meta name="robots" content="noindex">'))
for (const path of Object.keys(pages) as (keyof typeof pages)[]) {
  const markup = renderToString(<Marketing path={path} />)
  const title = path === '/' ? 'SubsRelay — ' + pages[path] : pages[path] + ' · SubsRelay'
  const output = html
    .replace('<div id="root"></div>', () => '<div id="root">' + markup + '</div>')
    .replace(/<title>.*?<\/title>/, '<title>' + title + '</title>')
    .replace('</head>', '<link rel="canonical" href="https://subsrelay.com' + path + '"></head>')
  await writeFile('dist' + (path === '/' ? '/index' : path) + '.html', output)
}
await writeFile(
  'dist/sitemap.xml',
  '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">' +
    Object.keys(pages)
      .map((p) => '<url><loc>https://subsrelay.com' + p + '</loc></url>')
      .join('') +
    '</urlset>',
)
