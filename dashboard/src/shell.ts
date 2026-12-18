let versionInfo: any = {}
let apiBase = ''
let linkedAccount: any
let pageLoad = 0
const planNames = {
  cloud: 'Cloud',
  free: 'Free',
  business: 'Business',
  local: 'Unlimited Local',
  unlimited: 'Unlimited Local',
}
const menus = [
  ['Workspace', 'overview', 'usage', 'logs'],
  ['Configuration', 'providers', 'keys', 'settings'],
]
const themeButton = $('theme')
function themeLabel() {
  const dark = document.documentElement.dataset.theme === 'dark'
  themeButton.innerHTML = icon(dark ? 'Sun' : 'Moon', 19)
  themeButton.title = 'Switch to ' + (dark ? 'light' : 'dark') + ' theme'
  themeButton.setAttribute('aria-label', themeButton.title)
}
function toggleTheme() {
  const mode = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark'
  window.subsrelayTheme.pick(mode)
  if (demo && location.protocol === 'file:') document.documentElement.dataset.theme = mode
  themeLabel()
}
new MutationObserver(themeLabel).observe(document.documentElement, {
  attributes: true,
  attributeFilter: ['data-theme'],
})
themeLabel()
themeButton.onclick = toggleTheme
const navItem = (key: string) =>
  `<a class="navlink" data-page="${key}" href="#${key}">${icon(navIcons[key], 18)}${titles[key]}${key === 'start' ? '<span id="setup-check"></span>' : ''}</a>`
$('navigation').innerHTML =
  menus
    .map(
      ([heading, ...pages]) =>
        `<div class="navgroup"><div class="navtitle">${heading}</div>${pages.map(navItem).join('')}</div>`,
    )
    .join('') +
  `<div class="navgroup resources"><div class="navtitle">Resources</div>${navItem('start')}</div>`
$('docs').innerHTML = icon('BookOpen', 18) + 'Documentation' + icon('ArrowUpRight', 15)
$('navigation').lastElementChild!.append($('docs'))
$('commands').innerHTML =
  icon('Search', 18) +
  '<span>Quick actions</span><kbd>' +
  (navigator.platform.includes('Mac') ? '⌘' : 'Ctrl') +
  ' K</kbd>'
$('show-nav').innerHTML = icon('Menu', 21)
$('hide-nav').innerHTML = icon('X', 20)
$('refresh').innerHTML = icon('RefreshCw', 16)
$('preview-tag').hidden = !demo
$('preview-tag').onclick = () =>
  modal(
    'Simulated data',
    '<p>This preview uses fictional accounts and requests. Changes stay in this tab and reset when you reload. It cannot contact agid or change your computer.</p><div class="modal-actions"><button class="btn primary" data-close>Got it</button></div>',
  )
function showNav(open: boolean) {
  $('app').classList.toggle('menu-open', open)
  $('veil').hidden = !open
  $('show-nav').setAttribute('aria-expanded', String(open))
  document.querySelector<HTMLElement>('.workspace')!.inert = open
  $('sidebar').inert = !open && matchMedia('(max-width: 900px)').matches
  if (open) $('hide-nav').focus()
}
$('show-nav').onclick = () => showNav(true)
$('hide-nav').onclick = $('veil').onclick = () => {
  showNav(false)
  $('show-nav').focus()
}
matchMedia('(max-width: 900px)').onchange = () => showNav(false)
$('navigation').onclick = () => showNav(false)
document.querySelector('.skip')!.addEventListener('click', (e) => {
  e.preventDefault()
  $('page-title').focus()
})
function updateAccount(a: any) {
  linkedAccount = a
  const name = a?.linked ? a.account || 'Linked account' : 'Local dashboard'
  const plan = a?.linked ? (planNames[a.plan] || a.plan || 'Linked') + ' plan' : 'This machine'
  $('identity').innerHTML =
    `<span class="avatar">${a?.linked ? esc(name.slice(0, 2).toUpperCase()) : icon('UserRound', 17)}</span><span><strong>${esc(name)}</strong><small>${esc(plan)}</small></span>${icon('ChevronsUpDown', 16)}`
}
function renderService(reachable: boolean) {
  $('service').innerHTML =
    `<span class="row">${icon('Server', 17)}Local server</span><span class="service-state ${reachable ? '' : 'offline'}"><i></i>${reachable ? 'Running' : 'Unavailable'}</span>${versionInfo.version ? `<span class="version">agid ${esc(versionInfo.version)}</span>` : ''}`
}
function renderEndpoint(base: string) {
  apiBase = base
  $('endpoint').innerHTML =
    `<span class="row local-label">${icon('Monitor', 17)}Local API</span>${base ? `<button id="copy-endpoint" aria-label="Copy API base URL" title="Copy ${esc(base)}"><span class="copy-label">API URL</span><code>${esc(base)}</code>${icon('Copy', 15)}</button>` : ''}`
  if (base) $('copy-endpoint').onclick = () => copy(base)
}
function syncSetup(data: any) {
  if (!data) return
  renderEndpoint(data.base_url)
  if (data.account) updateAccount(data.account)
  const checks = [data.keys > 0, data.agents?.some((a) => a.enabled && a.ready), data.used]
  if (data.account) checks.push(data.account.linked)
  $('setup-check').innerHTML = checks.every(Boolean)
    ? icon('CircleCheck', 16)
    : checks.filter(Boolean).length + '/' + checks.length
}
$('service').onclick = () => {
  showNav(false)
  modal(
    'Local server',
    `<div class="stack"><p>${esc($('service').querySelector('.service-state')?.textContent)} · agid ${esc(versionInfo.version || '')}</p>
    ${apiBase ? `<div class="field">API base URL<button class="btn" id="copy-service"><code>${esc(apiBase)}</code>${icon('Copy', 15)}</button></div>` : ''}
    <p class="muted">Manage the workspace, network access and startup options on this machine in Settings.</p>
    <button class="btn primary" id="service-settings">Open settings${icon('ArrowRight')}</button></div>`,
  )
  if (apiBase) $('copy-service').onclick = () => copy(apiBase)
  $('service-settings').onclick = () => go('settings')
}
$('identity').onclick = () => {
  showNav(false)
  modal(
    'Account',
    `<div class="stack">
    <p>${linkedAccount?.linked ? 'Signed in as <strong>' + esc(linkedAccount.account || 'SubsRelay user') + '</strong> · ' + esc(planNames[linkedAccount.plan] || linkedAccount.plan || 'Linked') : 'This dashboard runs on your computer.'}</p>
    <a href="https://portal.subsrelay.com/" target="_blank" rel="noopener noreferrer" class="btn">Account portal ${icon('ArrowUpRight')}</a>
    <button class="btn" id="logout">${icon('LogOut')}Sign out of dashboard</button></div>`,
  )
  $('logout').onclick = async () => {
    const btn = $('logout') as HTMLButtonElement
    btn.disabled = true
    try {
      await post('logout')
      if (demo) showLogin(true)
      else location.reload()
    } catch (e) {
      btn.disabled = false
      if (e.message !== 'login required') toast(e.message, true)
    }
  }
}
function showLogin(passwordSet: boolean) {
  session++
  pageLoad++
  state.page = ''
  clearTimeout(logTimer)
  clearTimeout(setupPoll)
  setupTests.clear()
  closeModal()
  $('app').hidden = true
  $('update').hidden = true
  $('setup-check').replaceChildren()
  logFilters = {}
  logOffset = 0
  graphProvider = ''
  $('gate').hidden = false
  $('content').replaceChildren()
  $('actions').replaceChildren()
  $('gate').innerHTML = `<div class="signin">
    <div class="wordmark"><img alt="" src="brand/mark.svg" width="34" height="34">SubsRelay</div>
    <form id="signin" class="card stack">
      <h1>Local dashboard</h1>
      ${demo ? '<p class="muted">Simulated data. Resume the preview without a password.</p>' : passwordSet === false ? '' : `<label class="field">Dashboard password<input id="password" required type="password" autocomplete="current-password"></label>`}
      ${passwordSet === false && !demo ? '' : `<button type="submit" class="btn primary">${demo ? 'Resume preview' : 'Sign in'}</button>`}
      <p role="alert" id="signin-error" class="error"></p>
      <p class="muted">For a one-time sign-in link, run this command on the computer running SubsRelay.</p>
      <button type="button" class="btn" id="copy-login"><code>agid dashboard</code>${icon('Copy', 16)}</button>
    </form></div>`
  $('copy-login').onclick = () => copy('agid dashboard')
  $('password')?.focus()
  $('signin').onsubmit = async (e) => {
    e.preventDefault()
    const button = $('signin').querySelector<HTMLButtonElement>('button[type=submit]')!
    button.disabled = true
    try {
      await post('login', { password: ($('password') as HTMLInputElement)?.value || '' })
      $('gate').replaceChildren()
      await boot()
    } catch (err) {
      button.disabled = false
      $('signin-error').textContent =
        err.status === 429
          ? 'Too many attempts. Try again in 15 minutes or use a one-time link.'
          : err.status === 401
            ? 'Incorrect password. Try again.'
            : 'Unable to sign in. Check that agid is running.'
    }
  }
}
function quickActions() {
  const actions = Object.keys(titles).map((page) => ({
    title: titles[page],
    glyph: navIcons[page],
    run: () => go(page),
  }))
  actions.push(
    { title: 'Create API key', glyph: 'Plus', run: () => createKey() },
    { title: 'Show failed requests', glyph: 'CircleAlert', run: () => openLogs({ errors: true }) },
    { title: 'Switch theme', glyph: 'SunMoon', run: toggleTheme },
  )
  if (apiBase) actions.push({ title: 'Copy API base URL', glyph: 'Copy', run: () => copy(apiBase) })
  modal(
    'Quick actions',
    '<div class="field"><input id="command" type="search" placeholder="Find a page or action…" aria-label="Find a page or action" autocomplete="off"><div id="commands-list"></div></div>',
  )
  const search = $('command') as HTMLInputElement
  let current = 0
  function show() {
    const items = actions.filter((a) => a.title.toLowerCase().includes(search.value.trim().toLowerCase()))
    $('commands-list').innerHTML =
      items.map((a) => `<button class="navlink">${icon(a.glyph)}${esc(a.title)}</button>`).join('') ||
      '<p class="muted">No matching actions</p>'
    const buttons = $('commands-list').querySelectorAll('button')
    buttons.forEach(
      (btn, i) =>
        (btn.onclick = () => {
          closeModal()
          items[i].run()
        }),
    )
    current = 0
    buttons[0]?.classList.add('chosen')
    search.onkeydown = (e) => {
      if (!buttons.length) return
      if (e.key === 'Enter') buttons[current].click()
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        buttons[current].classList.remove('chosen')
        current = (current + (e.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length
        buttons[current].classList.add('chosen')
        buttons[current].scrollIntoView({ block: 'nearest' })
      }
    }
  }
  search.oninput = show
  show()
  search.focus()
}
$('commands').onclick = quickActions
document.addEventListener('keydown', (e) => {
  if (!state.page || sheet.open) return
  if (e.key === 'Escape' && !$('veil').hidden) {
    showNav(false)
    $('show-nav').focus()
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    showNav(false)
    quickActions()
  }
})
function currentHash() {
  const raw = location.hash.slice(1)
  return Object.hasOwn(titles, raw) ? raw : ''
}
function go(page: string) {
  closeModal()
  if (!Object.hasOwn(titles, page)) page = 'overview'
  if (currentHash() === page) navigate(page)
  else location.hash = page
}
function navigate(page: string, initial?: any) {
  closeModal()
  showNav(false)
  state.page = page
  window.scrollTo(0, 0)
  $('page-title').textContent = titles[page]
  document.title = titles[page] + ' · SubsRelay'
  document.querySelectorAll<HTMLElement>('[data-page]').forEach((el) => {
    if (el.dataset.page === page) el.setAttribute('aria-current', 'page')
    else el.removeAttribute('aria-current')
  })
  $('range').hidden = !['overview', 'usage'].includes(page)
  $('content').innerHTML =
    '<div class="pending"><span></span>Loading ' + esc(titles[page].toLowerCase()) + '…</div>'
  $('actions').replaceChildren()
  refresh(initial)
}
window.addEventListener('hashchange', () => {
  if (!$('app').hidden) navigate(currentHash() || 'overview')
})
$('refresh').onclick = () => refresh()
async function refresh(initial?: any) {
  const epoch = ++pageLoad
  const page = state.page
  if (!page) return
  const button = $('refresh') as HTMLButtonElement
  button.disabled = true
  $('content').setAttribute('aria-busy', 'true')
  $('range').innerHTML = [1, 7, 30, 90]
    .map(
      (d) =>
        `<button data-days="${d}" class="${d === state.days ? 'active' : ''}" aria-pressed="${d === state.days}">${d === 1 ? 'Today' : d + ' days'}</button>`,
    )
    .join('')
  $('range')
    .querySelectorAll('button')
    .forEach(
      (b) =>
        (b.onclick = () => {
          state.days = Number(b.dataset.days)
          refresh()
        }),
    )
  try {
    await {
      overview: loadOverview,
      usage: loadUsage,
      logs: loadLogs,
      keys: loadKeys,
      providers: loadProviders,
      settings: loadSettings,
      start: () => loadStart(initial),
    }[page]()
    if (epoch === pageLoad) renderService(true)
  } catch (e) {
    if (epoch !== pageLoad || e.message === 'login required') return
    renderService(false)
    mount(
      `<div class="card pad">${empty('Unplug', 'Could not load ' + titles[page].toLowerCase(), e.message === 'Failed to fetch' ? 'Check that agid is running on this machine.' : e.message)}<button id="retry" class="btn">${icon('RefreshCw')}Try again</button></div>`,
    )
    $('retry').onclick = () => refresh()
  } finally {
    if (epoch === pageLoad) {
      button.disabled = false
      $('content').removeAttribute('aria-busy')
    }
  }
}
async function boot() {
  $('gate').hidden = true
  $('app').hidden = false
  showNav(false)
  updateAccount(null)
  renderEndpoint('')
  renderService(true)
  loadVersion().catch(() => {})
  if (currentHash() && currentHash() !== 'start') navigate(currentHash())
  else $('content').innerHTML = '<div class="pending"><span></span>Checking local server…</div>'
  let data: any
  try {
    data = await api('start')
    syncSetup(data)
  } catch {}
  if (!state.page && !$('app').hidden)
    navigate(
      currentHash() ||
        (data && ((data.account && !data.account.linked) || !data.keys || !data.agents.some((a) => a.ready))
          ? 'start'
          : 'overview'),
      data,
    )
}
boot()
