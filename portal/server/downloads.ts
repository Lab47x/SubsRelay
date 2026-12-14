// Public agid downloads on the site: the installers and each release's archives, served from the
// R2 bucket that the release workflow uploads to (see .github/workflows/release.yml).
//
//   /install.sh, /install.ps1           the installers of the latest release
//   /download/latest                    the latest release's tag, such as v1.2.3
//   /download/latest/<file>             redirects to that release's file
//   /download/<tag>/<file>              an archive or checksums.txt, cached for a year
//
// Bucket layout: install.sh, install.ps1, latest (the tag), releases/<tag>/<file>.

// The part of the R2 binding this module uses.
export type Bucket = {
  get(
    key: string,
  ): Promise<{ body: ReadableStream; size: number; httpEtag: string; text(): Promise<string> } | null>
}

const tag = /^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?$/
const file =
  /^(?:agid_(?:linux|darwin)_(?:amd64|arm64)\.tar\.gz|agid_windows_(?:amd64|arm64)\.zip|checksums\.txt)$/
const year = 'public, max-age=31536000, immutable'
const minutes = 'public, max-age=300'

const plain = (body: string, status: number, cache = 'no-store') =>
  new Response(body, {
    status,
    headers: { 'content-type': 'text/plain; charset=utf-8', 'cache-control': cache },
  })
const unpublished = () => plain('SubsRelay downloads are not published yet.\n', 503)

function contentType(name: string) {
  if (name.endsWith('.tar.gz')) return 'application/gzip'
  if (name.endsWith('.zip')) return 'application/zip'
  return 'text/plain; charset=utf-8'
}

async function latest(bucket: Bucket) {
  const object = await bucket.get('latest')
  const value = object ? (await object.text()).trim() : ''
  return tag.test(value) ? value : ''
}

// download answers a downloads path, or returns null for any other path.
export async function download(bucket: Bucket | undefined, path: string): Promise<Response | null> {
  const installer = path === '/install.sh' || path === '/install.ps1'
  if (!installer && path !== '/download' && !path.startsWith('/download/')) return null
  if (!bucket) return unpublished()
  if (installer) {
    const object = await bucket.get(path.slice(1))
    if (!object) return unpublished()
    // Plain text, so a browser shows the script for review instead of saving it.
    return new Response(object.body, {
      headers: {
        'content-type': 'text/plain; charset=utf-8',
        'cache-control': minutes,
        etag: object.httpEtag,
      },
    })
  }
  const parts = path.split('/').slice(2) // after "/download"
  if (parts[0] === 'latest' && parts.length <= 2) {
    const current = await latest(bucket)
    if (!current) return unpublished()
    if (parts.length === 1) return plain(current + '\n', 200, 'public, max-age=60')
    if (!file.test(parts[1])) return plain('Not found.\n', 404)
    return new Response(null, {
      status: 302,
      headers: { location: `/download/${current}/${parts[1]}`, 'cache-control': 'public, max-age=60' },
    })
  }
  if (parts.length !== 2 || !tag.test(parts[0]) || !file.test(parts[1])) return plain('Not found.\n', 404)
  const object = await bucket.get(`releases/${parts[0]}/${parts[1]}`)
  if (!object) return plain('Not found.\n', 404)
  const headers: Record<string, string> = {
    'content-type': contentType(parts[1]),
    'content-length': String(object.size),
    'cache-control': year,
    etag: object.httpEtag,
  }
  if (parts[1] !== 'checksums.txt') headers['content-disposition'] = `attachment; filename="${parts[1]}"`
  return new Response(object.body, { headers })
}
