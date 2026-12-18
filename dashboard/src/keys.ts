// Keep issued values in the one-time dialog only. The list API exposes a prefix.
interface RelayKey {
  id: string
  name: string
  prefix: string
  scope: 'global' | 'local'
  status: 'active' | 'disabled' | 'expired' | 'revoked'
  active: boolean
  profile: string
  created_at: number
  revoked_at?: number
  disabled_at?: number
  last_used_at?: number
  expires_at?: number
}
interface KeyInventory {
  keys: RelayKey[]
  profiles: { name: string; description: string }[]
  cloud: boolean
}
type KeyChange = 'disable' | 'enable' | 'rotate' | 'revoke' | 'scope'
type IssuedKey = { key: string; base_url: string; models: string[] }

function keyGlyph(name: string) {
  const glyph = /n8n|flow|automation/i.test(name)
    ? icon('Workflow', 19)
    : /code|cursor|continue/i.test(name)
      ? icon('CodeXml', 19)
      : /bot|agent|hermes/i.test(name)
        ? icon('Bot', 19)
        : /script|terminal|cli\b/i.test(name)
          ? icon('SquareTerminal', 19)
          : /web|chat/i.test(name)
            ? icon('AppWindow', 19)
            : icon('KeyRound', 18)
  return `<span class="key-glyph">${glyph}</span>`
}

function keyBadge(key: RelayKey) {
  const tone = key.active
    ? 'ok'
    : key.status === 'expired'
      ? 'warn'
      : key.status === 'revoked'
        ? 'err'
        : 'neutral'
  return pill(key.status.charAt(0).toUpperCase() + key.status.slice(1), tone)
}

function keyScope(key: RelayKey) {
  return key.scope === 'global' ? `${icon('Globe', 15)} Global` : `${icon('Monitor', 15)} Local`
}

async function loadKeys() {
  const epoch = pageLoad
  const data: KeyInventory = await api('keys')
  if (state.page !== 'keys' || pageLoad !== epoch) return
  const keys = data.keys
  const active = keys.filter((k) => k.active).length
  const sections = [
    ['All keys', keys.length],
    ['Active', active],
    ['Inactive', keys.length - active],
  ]
  const actions = `<button id="key-create" class="btn primary">${icon('Plus')} Create key</button>`
  const header = `<div class="key-tools between wrap">
    <div class="tabs" role="group" aria-label="Filter by key status">${sections
      .map(
        ([name, n], i) =>
          `<button data-key-group="${i}">${name} <span class="key-count">${n}</span></button>`,
      )
      .join('')}</div>
    <label class="key-search">${icon('Search', 16)}<input id="key-query" type="search" placeholder="Search keys" aria-label="Search keys by name, prefix or profile" autocomplete="off"></label>
  </div>`
  const body = keys.length
    ? `${header}<div id="key-list"></div>
    <div class="key-note row muted">${icon('ShieldCheck', 17)}<span>Only key prefixes are visible here. Rotate a lost key to replace it.</span></div>`
    : empty(
        'KeyRound',
        'Create your first API key',
        'Use a separate key for each app to track its usage and manage access.',
      )
  if (!mount(`<section class="card key-panel" aria-label="Your keys">${body}</section>`, actions)) return
  $('key-create').onclick = () => keyForm(data)
  if (!keys.length) return

  const search = $('key-query') as HTMLInputElement
  const tabs = document.querySelectorAll<HTMLButtonElement>('[data-key-group]')
  let selected = 0
  function draw() {
    const query = search.value.trim().toLowerCase()
    tabs.forEach((button, i) => {
      button.classList.toggle('active', i === selected)
      button.setAttribute('aria-pressed', String(i === selected))
    })
    const rows = keys.filter(
      (k) =>
        (!selected || k.active === (selected === 1)) &&
        [k.name, k.profile, k.prefix, k.status, k.scope].some((text) => text?.toLowerCase().includes(query)),
    )
    const list = $('key-list')
    list.innerHTML = rows.length
      ? `<div class="table-wrap"><table class="key-table">
      <thead><tr><th>App / key</th><th>Status</th><th>Profile</th><th>Scope</th><th>Last used</th><th>Expires</th><th aria-label="Key details"></th></tr></thead>
      <tbody>${rows
        .map(
          (key, i) => `<tr data-key-index="${i}">
        <td><button class="key-name" aria-label="Manage ${esc(key.name)}">${keyGlyph(key.name)}
          <span><strong>${esc(key.name)}</strong><code class="muted">${esc(key.prefix)}</code></span>
        </button></td>
        <td>${keyBadge(key)}</td>
        <td><code class="key-profile">${esc(key.profile)}</code></td>
        <td><span class="row key-scope">${keyScope(key)}</span></td>
        <td title="${key.last_used_at ? esc(when(key.last_used_at)) : ''}">${key.last_used_at ? esc(ago(key.last_used_at)) : 'Never'}</td>
        <td title="${key.expires_at ? esc(when(key.expires_at)) : ''}">${key.expires_at ? esc(new Date(key.expires_at * 1000).toLocaleDateString('en-GB', { dateStyle: 'medium' })) : 'Never'}</td>
        <td>${icon('ChevronRight', 17)}</td>
      </tr>`,
        )
        .join('')}</tbody></table></div>`
      : empty('Search', 'No matching keys', 'Choose a different status or clear the search.')
    list.querySelectorAll<HTMLElement>('[data-key-index]').forEach((row) => {
      row.onclick = () => keyDetails(rows[Number(row.dataset.keyIndex)], data)
    })
  }
  tabs.forEach((button, i) => {
    button.onclick = () => {
      selected = i
      draw()
    }
  })
  search.oninput = draw
  draw()
}

// Other screens and the command menu can create a key without changing routes.
async function createKey() {
  const page = state.page
  try {
    const inventory: KeyInventory = await api('keys')
    if (state.page === page) keyForm(inventory)
  } catch (e) {
    if (e.message !== 'login required') toast(e.message, true)
  }
}

function keyForm(data: KeyInventory) {
  const profiles = [...data.profiles].sort((a, b) => a.name.localeCompare(b.name))
  if (!profiles.length) {
    modal(
      'No profiles available',
      '<p>Set up a profile in <code>config.toml</code> before creating a key.</p>',
    )
    return
  }
  modal(
    'Create API key',
    `<form id="key-form">
    <div class="stack">
      <p class="muted">Give each app its own key to track usage and manage access independently.</p>
      <label class="field">Name<input name="name" id="key-name" placeholder="e.g. n8n workflows" maxlength="64" required autofocus autocomplete="off" pattern=".*\\S.*"></label>
      <label class="field">Access profile<select name="profile" id="key-profile">
        ${profiles.map((p) => `<option value="${esc(p.name)}" ${p.name === 'readonly' ? 'selected' : ''}>${esc(p.name)}</option>`).join('')}
      </select><span id="key-profile-hint" class="muted small"></span></label>
      <div class="key-choices">
        <label class="field">Expires<select name="expiry">
          <option value="0">Never</option><option value="30">In 30 days</option>
          <option value="90">In 90 days</option><option value="365">In 1 year</option>
        </select></label>
        <label class="field">Scope<select name="scope" ${data.cloud ? '' : 'disabled'}>
          <option value="local">Local only</option>${data.cloud ? '<option value="global">Local and Cloud</option>' : ''}
        </select></label>
      </div>
    </div>
    <p id="key-error" role="alert" class="error"></p>
    <div class="modal-actions"><button type="button" data-close class="btn">Cancel</button>
      <button class="btn primary" type="submit" id="key-submit">${icon('KeyRound')} Create key</button></div>
  </form>`,
  )
  const select = $('key-profile') as HTMLSelectElement
  const hint = () => {
    $('key-profile-hint').textContent = profiles[select.selectedIndex]?.description || ''
  }
  hint()
  select.onchange = hint
  const form = $('key-form') as HTMLFormElement
  form.onsubmit = (event) => {
    event.preventDefault()
    const values = new FormData(form)
    const name = String(values.get('name')).trim()
    if (!name) {
      $('key-error').textContent = 'Enter a name for this key.'
      return
    }
    void keySubmit('keys', {
      name,
      profile: values.get('profile'),
      expires_days: Number(values.get('expiry')),
      scope: values.get('scope') || 'local',
    })
  }
  $('key-name').focus()
}

function keyDetails(k: RelayKey, data: KeyInventory) {
  const global = k.scope === 'global'
  const changes: [KeyChange, string, string, string][] = []
  if (!k.revoked_at && k.status !== 'revoked') {
    changes.push([
      'rotate',
      'Rotate key',
      'Replace the secret and invalidate the current key immediately. Update any apps that use it.',
      icon('RefreshCw'),
    ])
    if (k.status === 'disabled')
      changes.push(['enable', 'Enable key', 'Allow apps to use this key again.', icon('Play')])
    else if (k.active)
      changes.push([
        'disable',
        'Disable key',
        'Pause access for every app using this key. You can enable it again later.',
        icon('Pause'),
      ])
    if (global || data.cloud)
      changes.push([
        'scope',
        global ? 'Make local' : 'Make global',
        global
          ? 'Stop accepting requests with this key through Cloud. Local access stays the same.'
          : 'Allow requests with this key through your Cloud address from anywhere.',
        global ? icon('Monitor') : icon('Globe'),
      ])
    changes.push([
      'revoke',
      'Revoke key',
      'Permanently block this key. Apps using it will need a new key.',
      icon('Trash2'),
    ])
  }
  modal(
    'Key details',
    `<div class="stack key-details">
    <div class="between wrap"><div class="row">${keyGlyph(k.name)}
      <div><h2>${esc(k.name)}</h2><code class="muted small">${esc(k.prefix)}</code></div>
    </div>${keyBadge(k)}</div>
    <dl>
      <dt>Profile</dt><dd><code>${esc(k.profile)}</code></dd>
      <dt>Scope</dt><dd class="row key-scope">${keyScope(k)}</dd>
      <dt>Created</dt><dd>${esc(when(k.created_at))}</dd>
      <dt>Last used</dt><dd>${k.last_used_at ? esc(when(k.last_used_at)) : 'Never'}</dd>
      <dt>Expires</dt><dd>${k.expires_at ? esc(when(k.expires_at)) : 'Never'}</dd>
      ${k.disabled_at ? `<dt>Disabled</dt><dd>${esc(when(k.disabled_at))}</dd>` : ''}
      ${k.revoked_at ? `<dt>Revoked</dt><dd>${esc(when(k.revoked_at))}</dd>` : ''}
    </dl>
    ${
      changes.length
        ? `<div class="key-controls"><h3>Manage access</h3>${changes
            .map(
              ([action, text, , glyph]) =>
                `<button class="btn ghost ${action === 'revoke' ? 'error' : ''}" id="key-${action}">${glyph}${text}${icon('ChevronRight', 16)}</button>`,
            )
            .join('')}</div>`
        : '<p class="muted">Revoked keys cannot be restored.</p>'
    }
  </div>`,
    'drawer',
  )
  for (const [action, text, description] of changes) {
    $('key-' + action).onclick = () => {
      modal(
        text + '?',
        `<div class="stack key-confirm">
        <div class="row">${keyGlyph(k.name)}<strong>${esc(k.name)}</strong></div>
        <p>${esc(description)}</p>
      </div><p id="key-error" role="alert" class="error"></p>
      <div class="modal-actions"><button class="btn" data-close autofocus>Cancel</button>
        <button id="key-submit" class="btn ${action === 'revoke' ? 'danger' : 'primary'}">${text}</button></div>`,
      )
      $('key-submit').onclick = () => {
        const body = action === 'scope' ? { scope: global ? 'local' : 'global' } : undefined
        void keySubmit('keys/' + encodeURIComponent(k.id) + '/' + action, body, action)
      }
    }
  }
}

async function keySubmit(path: string, values?: object, action?: KeyChange) {
  const button = $('key-submit') as HTMLButtonElement
  if (button.disabled) return
  const problem = $('key-error')
  problem.textContent = ''
  button.disabled = true
  try {
    const result = await post(path, values)
    if ($('key-submit') === button) {
      if (action === 'rotate' || !action) keyReceipt(result, !!action)
      else {
        closeModal()
        toast(
          {
            scope: 'Key scope updated',
            enable: 'Key enabled',
            disable: 'Key disabled',
            revoke: 'Key revoked',
          }[action],
        )
      }
    } else if (result.key) {
      toast('The key was issued after the dialog closed. Rotate it to get a new secret.', true)
    }
    if (state.page === 'keys' || state.page === 'start') refresh()
  } catch (e) {
    if (e.message !== 'login required') {
      if (problem.isConnected) problem.textContent = e.message
      else toast(e.message, true)
    }
    button.disabled = false
  }
}

function keyReceipt(data: IssuedKey, rotated: boolean) {
  const models = data.models || []
  const docs = (path: string, text: string) =>
    `<a href="https://docs.subsrelay.com/${path}" target="_blank" rel="noopener noreferrer">${text}</a>`
  modal(
    rotated ? 'API key rotated' : 'API key created',
    `<div class="stack key-receipt">
    <div class="key-warning row">${icon('LockKeyhole', 18)}<p>Save this key now. You won’t be able to see it again.</p></div>
    <div class="field"><strong>API key</strong><div class="key-copy">
      <code id="key-value">${esc(data.key)}</code><button class="btn sm" id="copy-key">${icon('Copy', 15)} Copy</button>
    </div></div>
    <div class="field"><strong>Base URL</strong><div class="key-copy">
      <code>${esc(data.base_url)}</code><button class="btn sm" id="copy-key-url">${icon('Copy', 15)} Copy</button>
    </div></div>
    <div class="field"><strong>Allowed models</strong>${
      models.length
        ? `<select id="key-model" aria-label="Model to use in the test command">${models.map((m) => `<option>${esc(m)}</option>`).join('')}</select>`
        : '<p class="muted">No models match this profile yet. Check Providers.</p>'
    }
    </div>
    <details><summary>Try a request in your terminal</summary>
      <div class="between wrap"><div class="segmented" role="group" aria-label="Shell">
        <button id="key-curl">curl</button><button id="key-ps">PowerShell</button></div>
        <button class="btn sm" id="copy-example">${icon('Copy', 15)} Copy</button></div>
      <pre id="key-example"></pre>
      <p class="small muted">Paste the key when prompted to keep it out of your shell history.</p>
    </details>
    <div class="row wrap">${docs('integrations', 'Integration guides')}${docs('network', 'Connect from Docker')}</div>
  </div><div class="modal-actions"><button class="btn primary" data-close>Done</button></div>`,
    'wide',
  )
  $('copy-key').onclick = () => {
    void copy(data.key)
  }
  $('copy-key-url').onclick = () => {
    void copy(data.base_url)
  }

  // Keep the secret out of command history. Quote server-provided strings as shell literals.
  let windows = /^Win/i.test(navigator.platform)
  const model = $('key-model') as HTMLSelectElement
  const example = $('key-example')
  const show = (ps: boolean) => {
    windows = ps
    const quote = (s: string) => "'" + s.replaceAll("'", ps ? "''" : "'\\''") + "'"
    const url = quote(data.base_url + '/chat/completions')
    const body = quote(
      JSON.stringify({ model: model?.value || 'MODEL', messages: [{ role: 'user', content: 'Say hello' }] }),
    )
    // One block in both shells: a terminal runs each pasted line as it arrives, so separate lines would
    // start the prompt early and it would read the rest of the paste as the key. The block's variables
    // end with it.
    example.textContent = ps
      ? `& {
  $secret = Read-Host 'API key' -AsSecureString
  $token = [System.Net.NetworkCredential]::new('', $secret).Password
  (Invoke-RestMethod ${url} -Method Post \`
    -Headers @{ Authorization = "Bearer $token" } \`
    -ContentType 'application/json' -Body ${body}).choices[0].message.content
}`
      : `(
  printf 'API key: '
  read -rs token
  printf '\\n'
  curl ${url} \\
    -H "Authorization: Bearer $token" \\
    -H 'Content-Type: application/json' \\
    -d ${body}
)`
    ;['key-curl', 'key-ps'].forEach((id, i) => {
      $(id).classList.toggle('active', Boolean(i) === ps)
      $(id).setAttribute('aria-pressed', String(Boolean(i) === ps))
    })
  }
  show(windows)
  $('key-curl').onclick = () => show(false)
  $('key-ps').onclick = () => show(true)
  if (model) model.onchange = () => show(windows)
  $('copy-example').onclick = () => {
    void copy(example.textContent || '')
  }
}
