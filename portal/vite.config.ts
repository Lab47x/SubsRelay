import { readFile } from 'node:fs/promises'
import { defineConfig, type Plugin } from 'vite'

const brand = new URL('../brand/', import.meta.url)

// Files from the shared brand folder that the site serves at fixed addresses.
const served: Record<string, string> = {
  '/brand/mark.svg': 'mark.svg',
  '/brand/wordmark.svg': 'wordmark.svg',
  '/brand/social.png': 'social.png',
  '/favicon.ico': 'favicon.ico',
  '/apple-touch-icon.png': 'apple-touch-icon.png',
  '/font-licenses.txt': 'fonts/LICENSES.txt',
}
const types: Record<string, string> = {
  svg: 'image/svg+xml',
  png: 'image/png',
  ico: 'image/x-icon',
  txt: 'text/plain; charset=utf-8',
}

function sharedBrand(): Plugin {
  return {
    name: 'shared-brand',
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        const file = served[req.url?.split('?')[0] ?? '']
        if (!file) return next()
        res.setHeader('Content-Type', types[file.split('.').pop()!])
        res.end(await readFile(new URL(file, brand)))
      })
    },
    async generateBundle() {
      for (const [path, file] of Object.entries(served))
        this.emitFile({
          type: 'asset',
          fileName: path.slice(1),
          source: await readFile(new URL(file, brand)),
        })
    },
  }
}

export default defineConfig({
  publicDir: false,
  plugins: [sharedBrand()],
  server: { fs: { allow: ['.', '../brand'] } },
})
