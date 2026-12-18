// Shared view helpers. Only text escaped by esc() can appear inside markup.
declare const demo: boolean
declare const glyphs: Record<string, string>
interface Window {
  subsrelayTheme: { pick(mode: string): void }
}
const $ = (id: string) => document.getElementById(id)!
const esc = (s: any) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!,
  )
const num = (n: number) => Number(n || 0).toLocaleString('en-US')
const compact = (n: number) =>
  Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 }).format(n || 0)
// agid's messages start in lower case, as Go errors do. Show them as sentences.
const sentence = (s: any) => {
  const text = String(s ?? '')
  return text.charAt(0).toUpperCase() + text.slice(1)
}
const usd = (n: number) => (n == null ? '–' : '$' + Number(n).toFixed(n > 0 && n < 1 ? 4 : 2))
const ms = (n: number) => (!n ? '–' : n < 1000 ? num(n) + ' ms' : (n / 1000).toFixed(2) + ' s')
const when = (n: number) =>
  n ? new Date(n * 1000).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' }) : '–'
function ago(n: number) {
  if (!n) return 'Never'
  const seconds = Math.max(0, Date.now() / 1000 - n)
  return seconds < 5
    ? 'Just now'
    : seconds < 60
      ? Math.floor(seconds) + 's ago'
      : seconds < 3600
        ? Math.floor(seconds / 60) + 'm ago'
        : seconds < 86400
          ? Math.floor(seconds / 3600) + 'h ago'
          : seconds < 7 * 86400
            ? Math.floor(seconds / 86400) + 'd ago'
            : new Date(n * 1000).toLocaleDateString('en-GB', { dateStyle: 'medium' })
}
const titles = {
  overview: 'Overview',
  usage: 'Usage',
  logs: 'Logs',
  keys: 'API keys',
  providers: 'Providers',
  settings: 'Settings',
  start: 'Get started',
}
const navIcons = {
  overview: 'LayoutDashboard',
  usage: 'ChartNoAxesCombined',
  logs: 'ScrollText',
  keys: 'KeyRound',
  providers: 'Blocks',
  settings: 'Settings2',
  start: 'Rocket',
}
const state = { page: '', days: 30 }
// Provider names as agid reports them. Local sources are named by the user; Ollama and LM Studio
// default to ollama and lmstudio. agid logs a request for a model it doesn't know as unknown.
const PROVIDERS = ['claude-code', 'codex', 'antigravity', 'openrouter', 'chatgpt', 'ollama', 'lmstudio']
const label = (name: string): string =>
  (
    ({
      'claude-code': 'Claude Code',
      codex: 'Codex',
      antigravity: 'Antigravity',
      openrouter: 'OpenRouter',
      chatgpt: 'ChatGPT',
      ollama: 'Ollama',
      lmstudio: 'LM Studio',
      unknown: 'Other',
    })[name] ||
    name ||
    'Other'
  ).toString()
const color = (name: string) => (PROVIDERS.includes(name) ? 'var(' + '--p-' + name + ')' : 'var(--quiet)')
function icon(name: string, size = 17) {
  const inner = Object.hasOwn(glyphs, name) ? glyphs[name] : glyphs.Circle
  return (
    '<svg aria-hidden="true" class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" width="' +
    size +
    '" height="' +
    size +
    '">' +
    inner +
    '</svg>'
  )
}
let brandCounter = 0
function brand(provider: string, size = 22) {
  return (
    '<span aria-hidden="true" class="provider-icon" style="width:' +
    size +
    'px;height:' +
    size +
    'px;color:' +
    color(provider) +
    '">' +
    (Object.hasOwn(providerMarks, provider)
      ? providerMarks[provider]
          .replace('id="gem"', 'id="gem' + ++brandCounter + '"')
          .replace('url(#gem)', 'url(#gem' + brandCounter + ')')
      : icon('Box', size)) +
    '</span>'
  )
}
const pill = (text: string, tone = 'neutral') =>
  '<span class="pill ' + esc(tone) + '"><i></i>' + esc(text) + '</span>'
function empty(iconName: string, title: string, description: string) {
  return (
    '<div class="empty-state">' +
    icon(iconName, 26) +
    '<h3>' +
    esc(title) +
    '</h3><p class="muted">' +
    esc(description) +
    '</p></div>'
  )
}
let toastTimer = 0
function toast(message: string, isError = false) {
  const box = $('toasts')
  if (!box) return
  box.classList.toggle('bad', isError)
  box.innerHTML = icon(isError ? 'CircleAlert' : 'CircleCheck', 19) + '<span>' + esc(message) + '</span>'
  clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => box.replaceChildren(), isError ? 6500 : 3200)
}
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast('Copied to clipboard')
    return true
  } catch {
    toast('Clipboard unavailable. Select the text and copy it manually.', true)
    return false
  }
}
const sheet = $('sheet') as HTMLDialogElement
function closeModal() {
  if (sheet.open) sheet.close()
}
sheet.addEventListener('close', () => {
  if (sheet.open) return

  document.body.append($('toasts'))
  sheet.replaceChildren()
})
sheet.addEventListener('click', (e) => {
  if ((e.target as Element).closest('[data-close]')) closeModal()
  if (e.target === sheet) {
    const box = sheet.getBoundingClientRect()
    if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom)
      closeModal()
  }
})
function modal(title: string, innerHtml: string, kind = 'normal') {
  const notices = $('toasts')
  sheet.className = kind
  sheet.innerHTML =
    '<div class="modal-head between"><h2 id="modal-title">' +
    esc(title) +
    '</h2><button type="button" class="btn ghost square sm" data-close aria-label="Close">' +
    icon('X', 19) +
    '</button></div>' +
    innerHtml
  sheet.append(notices)
  if (!sheet.open) sheet.showModal()
  sheet.scrollTop = 0
  return sheet
}
let session = 0
async function api(path: string, opts: RequestInit = {}): Promise<any> {
  const initial = session
  if (demo) return demoApi(path, opts)
  const res = await fetch('api/' + path, {
    ...opts,
    credentials: 'same-origin',
    mode: 'same-origin',
    cache: 'no-store',
    headers: { 'Content-Type': 'application/json', 'X-Agid-Dashboard': '1', ...opts.headers },
  })
  const body = await res.json().catch(() => null)
  if (initial !== session) throw new Error('login required')
  if (res.status === 401 && path !== 'login') {
    showLogin(body?.password_set)
    throw new Error('login required')
  }
  if (!res.ok || !body)
    throw Object.assign(
      new Error(sentence(body?.error) || (res.ok ? 'Unexpected response from agid' : res.statusText)),
      { status: res.status, body },
    )
  return body
}
const post = (path: string, body?: any) =>
  api(path, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
function mount(html: string, actionsHtml = ''): boolean {
  if (!state.page || !document.getElementById('content')) return false
  $('content').innerHTML = html
  $('actions').innerHTML = actionsHtml
  return true
}
