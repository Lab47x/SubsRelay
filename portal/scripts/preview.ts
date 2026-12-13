import { readFile, readdir, writeFile, mkdir } from 'node:fs/promises'
import { readFileSync } from 'node:fs'
import { build } from 'esbuild'
import { resolve } from 'node:path'

const dist = 'dist/assets/'
const mark = 'data:image/svg+xml;base64,' + (await readFile('public/brand/mark.svg')).toString('base64')
const css = (
  await Promise.all(
    (await readdir(dist))
      .filter((f) => f.endsWith('.css'))
      .sort()
      .reverse()
      .map((f) => readFile(dist + f, 'utf8')),
  )
)
  .join('\n')
  .replace(
    /url\(["']?\/assets\/([^"')]+)["']?\)/g,
    (_, name) =>
      'url(data:font/' +
      name.split('.').at(-1) +
      ';base64,' +
      readFileSync(dist + name).toString('base64') +
      ')',
  )
const result = await build({
  entryPoints: ['scripts/preview-app.tsx'],
  bundle: true,
  write: false,
  minify: true,
  platform: 'browser',
  format: 'iife',
  inject: [resolve('scripts/preview-router.ts')],
  loader: { '.css': 'empty' },
  define: {
    'process.env.NODE_ENV': '"production"',
    'import.meta.env': '{"DEV":true,"VITE_LIVE_API":"false"}',
  },
})
const js = result.outputFiles[0].text.replaceAll('/brand/mark.svg', mark).replaceAll('</script', '<\\/script')
const licenses = await readFile('public/font-licenses.txt', 'utf8')
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>SubsRelay · Interactive preview</title><link rel="icon" href="${mark}"><style>${css}</style></head>
<body><div id="root"></div><script>${js}</script><template id="font-licenses">${licenses.replaceAll('<', '&lt;')}</template></body></html>`
await mkdir('preview', { recursive: true })
await writeFile('preview/SubsRelay.html', html)
