import { readFile, writeFile } from 'node:fs/promises'
import { chromium } from '@playwright/test'
import { brandDir } from './brand-kit'

// Renders the raster brand files the site serves, from tokens.css, the mark and the wordmark:
//   social.png            the 1200x630 link-preview image (og:image)
//   apple-touch-icon.png  the 180x180 home-screen icon
//   favicon.ico           16, 32 and 48 px icons for browsers that ask for /favicon.ico
// Run `npm run brand:images` in portal/ after changing any of them, and commit the output.

const read = (name: string) => readFile(new URL(name, brandDir), 'utf8')
const font = (await readFile(new URL('fonts/dm-sans-latin-standard-normal.woff2', brandDir))).toString(
  'base64',
)
const [tokens, mark, wordmark] = await Promise.all([
  read('tokens.css'),
  read('mark.svg'),
  read('wordmark.svg'),
])
const base = `<style>${tokens}
@font-face { font-family: 'DM Sans Variable'; font-weight: 100 1000; src: url(data:font/woff2;base64,${font}) format('woff2'); }
* { margin: 0; box-sizing: border-box; }
html, body { width: 100%; height: 100%; }
body { font-family: var(--sans); color: var(--ink); }
svg { display: block; width: 100%; height: 100%; }
</style>`

const social = `${base}<body style="background: var(--paper); padding: 88px 96px; display: grid; align-content: space-between;">
  <div style="width: 410px; height: 96px">${wordmark}</div>
  <div>
    <div style="font-size: 76px; font-weight: 570; line-height: 1.04; letter-spacing: -0.055em; max-width: 900px">
      One API for your AI subscriptions.
    </div>
    <div style="margin-top: 28px; font-size: 32px; color: var(--quiet); letter-spacing: -0.02em">
      Claude, ChatGPT, Google and local models, from any app.
    </div>
  </div>
  <div style="position: absolute; left: 0; right: 0; bottom: 0; height: 14px; background: var(--signal)"></div>
</body>`
const icon = (padding: number, background: string) =>
  `${base}<body style="background: ${background}; padding: ${padding}%">${mark}</body>`

const browser = await chromium.launch()
async function shot(html: string, width: number, height: number) {
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 1 })
  await page.setContent(html)
  await page.evaluate(() => document.fonts.ready)
  const png = await page.screenshot({ omitBackground: true })
  await page.close()
  return png
}
try {
  await writeFile(new URL('social.png', brandDir), await shot(social, 1200, 630))
  await writeFile(new URL('apple-touch-icon.png', brandDir), await shot(icon(14, 'var(--paper)'), 180, 180))
  // An .ico file is a small directory of images; each entry here is a PNG.
  const sizes = [16, 32, 48]
  const pngs = await Promise.all(sizes.map((size) => shot(icon(4, 'transparent'), size, size)))
  const header = Buffer.alloc(6 + 16 * sizes.length)
  header.writeUInt16LE(0, 0)
  header.writeUInt16LE(1, 2) // icon
  header.writeUInt16LE(sizes.length, 4)
  let offset = header.length
  sizes.forEach((size, i) => {
    const entry = 6 + 16 * i
    header.writeUInt8(size, entry)
    header.writeUInt8(size, entry + 1)
    header.writeUInt16LE(1, entry + 4) // colour planes
    header.writeUInt16LE(32, entry + 6) // bits per pixel
    header.writeUInt32LE(pngs[i].length, entry + 8)
    header.writeUInt32LE(offset, entry + 12)
    offset += pngs[i].length
  })
  await writeFile(new URL('favicon.ico', brandDir), Buffer.concat([header, ...pngs]))
} finally {
  await browser.close()
}
