import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const script = await readFile(new URL('../../brand/theme.js', import.meta.url), 'utf8')

// Runs brand/theme.js on a stand-in page at url, with the system set to dark or light and the
// browser holding cookie. The stand-in keeps one cookie, as a browser would for these tests.
function load(url: string, systemDark: boolean, cookie = '') {
  const written: string[] = []
  const attributes: Record<string, string> = {}
  let onChange = () => {}
  const system = {
    matches: systemDark,
    addEventListener: (_: string, listener: () => void) => (onChange = listener),
  }
  const document = {
    documentElement: { setAttribute: (name: string, value: string) => (attributes[name] = value) },
    get cookie() {
      return cookie
    },
    set cookie(value: string) {
      written.push(value)
      cookie = /; Max-Age=0;/.test(value) ? '' : value.split('; ')[0]
    },
  }
  const window: { subsrelayTheme?: { pick(theme: string): void } } = {}
  new Function('window', 'document', 'location', 'matchMedia', script)(
    window,
    document,
    new URL(url),
    () => system,
  )
  return {
    theme: () => attributes['data-theme'],
    written,
    pick: (theme: string) => window.subsrelayTheme!.pick(theme),
    setSystem(dark: boolean) {
      system.matches = dark
      onChange()
    },
  }
}

test('with no pick, the theme follows the system, also when it changes', () => {
  const page = load('https://subsrelay.com/', true)
  assert.equal(page.theme(), 'dark')
  page.setSystem(false)
  assert.equal(page.theme(), 'light')
  // A cookie that holds anything but light or dark is no pick.
  assert.equal(load('https://subsrelay.com/', true, 'subsrelay_theme=blue').theme(), 'dark')
})

test('a pick wins over the system and is shared by every subsrelay.com host', () => {
  const page = load('https://docs.subsrelay.com/quickstart', false, 'a=1')
  page.pick('dark')
  assert.equal(page.theme(), 'dark')
  assert.deepEqual(page.written, [
    'subsrelay_theme=dark; Path=/; Max-Age=31536000; SameSite=Lax; Domain=subsrelay.com; Secure',
  ])
  page.setSystem(true)
  page.setSystem(false)
  assert.equal(page.theme(), 'dark')
  // Another host reads the same cookie.
  assert.equal(load('https://portal.subsrelay.com/machines', false, 'subsrelay_theme=dark').theme(), 'dark')
})

test('picking the system’s own theme forgets the pick', () => {
  const page = load('https://subsrelay.com/', true, 'subsrelay_theme=light')
  assert.equal(page.theme(), 'light')
  page.pick('dark')
  assert.equal(
    page.written.at(-1),
    'subsrelay_theme=; Path=/; Max-Age=0; SameSite=Lax; Domain=subsrelay.com; Secure',
  )
  page.setSystem(false)
  assert.equal(page.theme(), 'light')
})

test('off subsrelay.com, such as the local dashboard, the pick stays on its own host', () => {
  const page = load('http://127.0.0.1:8787/dashboard/', false)
  page.pick('dark')
  assert.deepEqual(page.written, ['subsrelay_theme=dark; Path=/; Max-Age=31536000; SameSite=Lax'])
  // Look-alike names are not subsrelay.com.
  for (const url of ['https://subsrelay.com.example/', 'https://notsubsrelay.com/']) {
    const lookalike = load(url, false)
    lookalike.pick('dark')
    assert.doesNotMatch(lookalike.written[0], /Domain/, url)
  }
})
