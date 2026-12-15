import { readdirSync, readFileSync } from 'node:fs'
import { readFile } from 'node:fs/promises'
import { defineConfig, type Plugin } from 'vite'

const brand = new URL('../brand/', import.meta.url)
const docImages = new URL('./src/docs/images/', import.meta.url)

// Files the site serves at fixed addresses: some from the shared brand folder, and the docs'
// screenshots (plain files, so the prerender script never has to import an image).
const served: Record<string, URL> = {
  '/brand/mark.svg': new URL('mark.svg', brand),
  '/brand/wordmark.svg': new URL('wordmark.svg', brand),
  '/brand/social.png': new URL('social.png', brand),
  '/favicon.ico': new URL('favicon.ico', brand),
  '/apple-touch-icon.png': new URL('apple-touch-icon.png', brand),
  '/font-licenses.txt': new URL('fonts/LICENSES.txt', brand),
}
for (const name of readdirSync(docImages))
  if (name.endsWith('.webp')) served['/docs/images/' + name] = new URL(name, docImages)
const types: Record<string, string> = {
  svg: 'image/svg+xml',
  png: 'image/png',
  webp: 'image/webp',
  ico: 'image/x-icon',
  txt: 'text/plain; charset=utf-8',
}

function sharedFiles(): Plugin {
  return {
    name: 'shared-files',
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        const file = served[req.url?.split('?')[0] ?? '']
        if (!file) return next()
        res.setHeader('Content-Type', types[file.pathname.split('.').pop()!])
        res.end(await readFile(file))
      })
    },
    async generateBundle() {
      for (const [path, file] of Object.entries(served))
        this.emitFile({ type: 'asset', fileName: path.slice(1), source: await readFile(file) })
    },
  }
}

// brand/theme.js picks the light or dark theme, so it runs inline at the top of <head>, before the page
// paints. The Worker's Content-Security-Policy allows it by its hash (themeScript in server/index.ts).
const themeScript = readFileSync(new URL('theme.js', brand), 'utf8')
function theme(): Plugin {
  return {
    name: 'theme',
    transformIndexHtml: () => [{ tag: 'script', children: themeScript, injectTo: 'head-prepend' }],
  }
}

export default defineConfig({
  publicDir: false,
  plugins: [theme(), sharedFiles()],
  server: { fs: { allow: ['.', '../brand'] } },
})
