import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { brandDir, darkSelector, parseTokens, renderBrand } from '../scripts/brand-kit'

const tokensCss = await readFile(new URL('tokens.css', brandDir), 'utf8')
const tokens = parseTokens(tokensCss)

// Every portal source file a colour could be written in.
async function sources() {
  const files = ['index.html', 'vite.config.ts', 'playwright.config.ts']
  for (const dir of ['src', 'server', 'scripts', 'tests'])
    for (const name of await readdir(dir, { recursive: true }))
      if (/\.(css|ts|tsx)$/.test(name)) files.push(dir + '/' + name)
  return Promise.all(files.map(async (file) => ({ file, text: await readFile(file, 'utf8') })))
}

// Other companies' logos keep their own colours, only in src/Flow.tsx, which draws them.
const logos = {
  Claude: ['#da7554'],
  Gemini: ['#ed4a46', '#f7b832', '#37b86d', '#3289ff', '#775cee'],
  n8n: ['#f04869'],
  OpenCode: ['#aaa9a9'],
  Google: ['#4285f4', '#34a853', '#fbbc05', '#ea4335'],
}
const thirdParty: Record<string, string[]> = {
  'src/Flow.tsx': Object.values(logos).flat(),
  'index.html': [tokens.light.paper, tokens.dark.paper], // theme-color cannot read a CSS variable
}

test('colours are written only in brand/tokens.css', async () => {
  const found: string[] = []
  for (const { file, text } of await sources()) {
    if (file === 'tests/brand.test.ts') continue
    const allowed = thirdParty[file] ?? []
    for (const [value] of text.matchAll(/(?<![\w&/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b/g))
      if (!allowed.includes(value.toLowerCase())) found.push(file + ': ' + value)
    for (const [value] of text.matchAll(/\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(/g))
      found.push(file + ': ' + value)
  }
  assert.deepEqual(found, [], 'Use a token from brand/tokens.css, or add one there.')
})

test('every CSS variable the portal reads is defined', async () => {
  const files = await sources()
  const defined = new Set(
    [tokensCss, ...files.map((f) => f.text)].flatMap((text) =>
      [...text.matchAll(/(--[a-z0-9-]+)\s*['"]?\s*:/g)].map((m) => m[1]),
    ),
  )
  const used = files.flatMap(({ file, text }) =>
    [...text.matchAll(/var\((--[a-z0-9-]+)/g)].map((m) => [file, m[1]]),
  )
  assert.deepEqual(
    used.filter(([, name]) => !defined.has(name)).map((pair) => pair.join(': ')),
    [],
  )
  // Tokens nothing uses are leftovers.
  const read = new Set(used.map(([, name]) => name))
  const unused = [...tokensCss.matchAll(/^\s*(--[a-z0-9-]+):/gm)]
    .map((m) => m[1])
    .filter((name) => !read.has(name))
  assert.deepEqual(unused, [])
})

test('tokens.json and brand-kit.html are up to date', async () => {
  const { json, html } = await renderBrand()
  const stale = 'Run `npm run brand` in portal/ and commit the result.'
  assert.equal(await readFile(new URL('tokens.json', brandDir), 'utf8'), json, stale)
  assert.equal(await readFile(new URL('brand-kit.html', brandDir), 'utf8'), html, stale)
})

// Colours that look right on both themes: Action and its gradient keep their fill so white text stays
// readable, the install console and the homepage chip are dark anyway, and the rest are bright marks.
const sameInBoth = [
  'action',
  'action-light',
  'action-hover',
  'console',
  'console-active',
  'console-text',
  'online',
  'qr-ink',
  'qr-paper',
  'signal-soft',
  'signal-glow',
  'art-port-ring',
  'art-chip-light',
  'art-chip',
  'art-chip-dark',
  'art-chip-edge',
  'art-pin',
  'art-chip-shadow',
]
test('every colour has a dark value, unless it looks right on both themes', () => {
  const missing = Object.keys(tokens.light).filter((name) => !tokens.dark[name] && !sameInBoth.includes(name))
  assert.deepEqual(missing, [], 'Add a dark value under ' + darkSelector + ' in brand/tokens.css.')
  assert.deepEqual(
    sameInBoth.filter((name) => tokens.dark[name] || !tokens.light[name]),
    [],
    'sameInBoth lists a token that has a dark value or no longer exists',
  )
})

function contrast(a: string, b: string) {
  const luminance = (hex: string) => {
    const [r, g, b] = [1, 3, 5].map((i) => {
      const c = parseInt(hex.slice(i, i + 2), 16) / 255
      return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
    })
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

test('text keeps WCAG AA contrast in the light and dark themes', () => {
  for (const [name, set] of [
    ['light', tokens.light],
    ['dark', { ...tokens.light, ...tokens.dark }],
  ] as const) {
    for (const surface of ['paper', 'panel'])
      for (const [text, minimum] of [
        ['ink', 4.5],
        ['quiet', 4.5],
        ['action-text', 4.5],
        ['success', 4.5],
        ['danger', 4.5],
        ['focus', 3],
        ['signal', 3],
      ] as const)
        assert.ok(
          contrast(set[text], set[surface]) >= minimum,
          `${name}: ${text} on ${surface} is ${contrast(set[text], set[surface]).toFixed(2)}:1`,
        )
    assert.ok(contrast('#ffffff', set.action) >= 4.5, `${name}: white on action`)
    // Secondary text, text on tints, and --paper as the text on ink surfaces (dark buttons, the active
    // nav item, tooltips) and on danger buttons, which turn light in the dark theme.
    for (const [text, surface] of [
      ['ink-soft', 'paper'],
      ['ink-muted', 'panel'],
      ['quiet-warm', 'panel'],
      ['quiet', 'paper-sunk'],
      ['signal-ink', 'signal-tint-strong'],
      ['success-ink', 'success-wash'],
      ['note-ink', 'panel'],
      ['paper', 'ink'],
      ['paper', 'ink-raised'],
      ['paper', 'danger'],
    ] as const)
      assert.ok(
        contrast(set[text], set[surface]) >= 4.5,
        `${name}: ${text} on ${surface} is ${contrast(set[text], set[surface]).toFixed(2)}:1`,
      )
  }
})
