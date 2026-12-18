let settingsRevision = 0

async function loadSettings() {
  const revision = ++settingsRevision
  // A missing uninstall facility must never block normal settings.
  const [d, plan] = await Promise.all([
    api('settings'),
    api('uninstall').catch((err) => ({ problem: err.message })),
  ])
  if (state.page !== 'settings' || revision !== settingsRevision) return
  const startup = d.start_at_login
  function heading(glyph: string, title: string, extra = '') {
    return `<div class="between wrap settings-heading"><h2>${glyph}${title}</h2>${extra}</div>`
  }
  function command(id: string, value: string) {
    return `<div class="settings-command"><code>${esc(value)}</code><button class="btn ghost square" data-settings-copy="${esc(value)}" aria-label="Copy ${id}" title="Copy ${id}">${icon('Copy', 16)}</button></div>`
  }
  function startText(on: boolean) {
    return on
      ? 'SubsRelay starts in the background when you sign in to this computer.'
      : 'Start SubsRelay manually with <code>agid serve</code> after you sign in.'
  }
  function passwordState() {
    return `${heading(icon('LockKeyhole', 19), 'Dashboard password', d.password_set ? pill('Set', 'ok') : pill('Not set'))}
      <p class="muted">${d.password_set ? 'Sign in with a password or a one-time link from this computer.' : 'Set a password to sign in from your browser without a one-time link.'}</p>
      <div class="row wrap settings-pw-actions">
        <button id="settings-password" class="btn ${d.password_set ? '' : 'primary'}">${d.password_set ? 'Change' : 'Set'} password</button>
        ${d.password_set ? '<button id="settings-remove" class="btn ghost error">Remove password</button>' : ''}
      </div>`
  }
  if (
    !mount(`<div class="settings-grid">
      <div class="stack">
        <section class="card pad settings-panel">
          ${heading(icon('FolderOpen', 20), 'Working folder')}
          <p class="muted">Agents run here unless a key’s profile specifies a different folder.</p>
          <form id="settings-folder">
            <div class="settings-input-row">
              <input aria-label="Working folder" id="settings-path" class="mono" type="text" autocomplete="off" spellcheck="false" required value="${esc(d.workspace)}" ${d.local ? '' : 'readonly'}>
              ${d.local ? '<button class="btn" id="settings-save" type="submit" disabled>Save folder</button>' : ''}
            </div>
            <p class="small muted">Changing folders ends access to sessions in the previous folder.</p>
            ${d.local ? '' : `<p class="small muted">Network access is enabled. Set <code>workspace</code> in <code>${esc(d.config_file)}</code> on this computer and restart SubsRelay.</p>`}
            <p class="error" id="settings-folder-result" role="alert"></p>
          </form>
          ${
            startup?.available
              ? `<div class="settings-sub">
            <div class="between">
              <div><h3 id="settings-start-label">Start at login</h3><p id="settings-start-description" class="muted">${startText(startup.on)}</p></div>
              <button class="settings-switch" role="switch" aria-checked="${!!startup.on}" aria-labelledby="settings-start-label" aria-describedby="settings-start-description" id="settings-start-toggle"><span></span></button>
            </div>
            <p id="settings-start-result" class="error" role="alert">${esc(sentence(startup.error))}</p>
          </div>`
              : ''
          }
        </section>
        <section class="card pad settings-panel">
          ${heading(icon('Network', 19), 'API access', d.local ? pill('This computer only', 'ok') : pill('Network access', 'warn'))}
          <p class="muted">${d.local ? 'Only apps on this computer can reach the API.' : 'Other computers that can reach this address can use the API with a key.'}</p>
          <div class="settings-net">
            <div><span class="muted">Listen address</span><code>${esc(d.listen)}</code></div>
            <div><span class="muted">Config file</span><code>${esc(d.config_file)}</code></div>
          </div>
          <p class="muted settings-tls">For Docker or LAN access, set <code>listen</code>, <code>tls_cert</code> and <code>tls_key</code> in your config file, then restart SubsRelay.</p>
          <a href="https://docs.subsrelay.com/network" target="_blank" rel="noopener noreferrer" class="link settings-docs">Network guide ${icon('ArrowUpRight', 16)}</a>
        </section>
      </div>
      <div class="stack">
        <section class="card pad settings-panel">
          <div id="settings-password-region">${passwordState()}</div>
          <div class="settings-sub">
            <h3>One-time sign-in link</h3>
            <p class="muted">Run this command in a terminal on this computer to generate a link.</p>
            ${command('dashboard command', 'agid dashboard')}
          </div>
        </section>
        ${
          plan.available
            ? `<section class="card pad settings-panel">
          ${heading(icon('Trash2', 19), 'Uninstall SubsRelay')}
          <p class="muted">Apps that rely on this server will stop working. You can choose to keep your settings and keys.</p>
          ${
            plan.local
              ? '<button id="settings-uninstall" class="btn settings-danger">Review uninstall options</button>'
              : `<p class="muted settings-tls">Uninstall directly on this computer by running</p>${command('uninstall command', 'agid uninstall')}`
          }
        </section>`
            : plan.problem
              ? `<p class="error" role="alert">Couldn’t load uninstall options. ${esc(plan.problem)}</p>`
              : ''
        }
      </div>
    </div>`)
  )
    return

  const folder = $('settings-folder') as HTMLFormElement
  const path = $('settings-path') as HTMLInputElement
  const save = $('settings-save') as HTMLButtonElement
  const folderResult = $('settings-folder-result')
  function updateSave() {
    save.disabled = !path.value.trim() || path.value === d.workspace
    folderResult.textContent = ''
  }
  if (save) path.oninput = updateSave
  folder.onsubmit = async (event) => {
    event.preventDefault()
    if (!d.local || !save || save.disabled) return
    path.readOnly = save.disabled = true
    folderResult.textContent = ''
    try {
      const result = await post('settings/workspace', { workspace: path.value })
      d.workspace = path.value = result.workspace
      if (folder.isConnected) toast('Working folder saved for new runs.')
    } catch (e) {
      folderResult.textContent = e.message
      save.disabled = false
    } finally {
      path.readOnly = false
    }
  }

  const toggle = $('settings-start-toggle') as HTMLButtonElement
  if (toggle)
    toggle.onclick = async () => {
      toggle.disabled = true
      const hint = $('settings-start-result')
      const description = $('settings-start-description')
      hint.textContent = ''
      try {
        const result = await post('settings/start-at-login', {
          on: toggle.getAttribute('aria-checked') !== 'true',
        })
        toggle.setAttribute('aria-checked', String(!!result.on))
        description.innerHTML = startText(result.on)
        if (result.error) hint.textContent = sentence(result.error)
        else if (toggle.isConnected)
          toast(result.on ? 'Start at login enabled.' : 'SubsRelay will run until you restart or sign out.')
      } catch (e) {
        hint.textContent = e.message
      } finally {
        toggle.disabled = false
      }
    }
  document.querySelectorAll<HTMLButtonElement>('[data-settings-copy]').forEach((button) => {
    button.onclick = () => copy(button.dataset.settingsCopy)
  })

  const passwordRegion = $('settings-password-region')
  passwordRegion.onclick = (event) => {
    const action = (event.target as HTMLElement).closest('button')
    if (!action) return
    const remove = action.id === 'settings-remove'
    const verb = remove ? 'Remove' : d.password_set ? 'Change' : 'Set'
    const dialog = modal(
      verb + ' dashboard password',
      `
      <form id="settings-credentials" class="settings-modal" autocomplete="${demo ? 'off' : 'on'}">
        ${demo ? '<p class="settings-warning">Use sample passwords only. This preview does not save passwords.</p>' : ''}
        <p class="muted">${remove ? 'You’ll need a one-time link from agid dashboard to sign in. ' : ''}Saving signs out all other dashboard sessions.</p>
        <input type="text" autocomplete="username" value="SubsRelay dashboard" hidden>
        ${d.password_set ? '<label class="field">Current password<input type="password" name="current" autocomplete="current-password" required></label>' : ''}
        ${
          remove
            ? ''
            : `<label class="field">New password<input type="password" name="password" autocomplete="new-password" required minlength="8" maxlength="72" aria-describedby="settings-length">
          <span id="settings-length" class="muted small">At least 8 characters, up to 72 UTF-8 bytes.</span></label>`
        }
        <p class="error" role="alert" id="settings-password-error"></p>
        <div class="modal-actions"><button type="button" class="btn" data-close>Cancel</button>
          <button type="submit" class="btn ${remove ? 'danger' : 'primary'}">${verb} password</button>
        </div>
      </form>`,
    )
    const form = dialog.querySelector<HTMLFormElement>('form')
    form.querySelector<HTMLInputElement>('input[type="password"]').focus()
    const submit = form.querySelector<HTMLButtonElement>('button[type="submit"]')
    const result = $('settings-password-error')
    form.onsubmit = async (event) => {
      event.preventDefault()
      if (submit.disabled) return
      const fields = new FormData(form)
      const password = String(fields.get('password') ?? '')
      if (!remove && new TextEncoder().encode(password).length > 72) {
        result.textContent = 'Use a shorter password. Some characters use more than one byte.'
        return
      }
      submit.disabled = true
      result.textContent = ''
      try {
        const updated = await post('settings/password', { current: fields.get('current') || '', password })
        form.reset()
        if (form.isConnected) closeModal()
        if (!passwordRegion.isConnected) return
        d.password_set = updated.password_set
        passwordRegion.innerHTML = passwordState()
        if (dialog.open === false) $('settings-password').focus()
        toast(
          d.password_set ? 'Dashboard password saved.' : 'Password removed. Use a one-time link to sign in.',
        )
      } catch (e) {
        result.textContent = e.message
        submit.disabled = false
      }
    }
  }
  if (plan.available && plan.local) $('settings-uninstall').onclick = () => settingsUninstall(plan)
}

function settingsUninstall(plan: any) {
  const dialog = modal(
    'Uninstall SubsRelay',
    `<div class="settings-modal">
    <p class="muted">Choose what to remove from this computer. Review the affected files before confirming.</p>
    <div id="settings-modes" role="radiogroup" aria-label="What to remove">
      <label><input type="radio" name="settings-mode" value="program"><span><strong>Program only</strong><span class="muted">Keep settings, keys, sign-ins and usage for a later install.</span></span></label>
      <label><input type="radio" name="settings-mode" value="everything"><span><strong>Everything</strong><span class="muted">Delete local data and unlink this computer from your account.</span></span></label>
    </div>
    <div id="settings-impact" aria-live="polite"></div>
    <div class="modal-actions"><button class="btn" data-close>Cancel</button><button class="btn" id="settings-review" disabled>Review removal ${icon('ArrowRight', 16)}</button></div>
  </div>`,
    'wide',
  )
  const review = $('settings-review') as HTMLButtonElement
  const impact = $('settings-impact')
  const items = (values: string[] = []) => values.map((v) => `<li>${esc(v)}</li>`).join('')
  let selected: string
  dialog.querySelectorAll<HTMLInputElement>('[name="settings-mode"]').forEach((radio) => {
    radio.onchange = () => {
      selected = radio.value
      const summary = plan[selected]
      review.disabled = !summary
      if (summary)
        impact.innerHTML = `<div class="settings-impact">
        <div><h3>Removes</h3><ul>${items(summary.removes)}</ul></div>
        <div><h3>Keeps</h3><ul>${items(summary.keeps)}</ul></div>
      </div>`
    }
  })
  review.onclick = () => {
    if (!plan.local || !plan[selected]) return
    const all = selected === 'everything'
    const title = all ? 'Remove everything' : 'Remove program'
    modal(
      title + '?',
      `<div class="settings-modal">
      <p>${
        all
          ? 'This permanently deletes the program, local settings, API keys, usage and sign-ins. This action cannot be undone.'
          : 'The program will stop and be deleted. Settings, API keys, sign-ins and usage will stay on this computer.'
      }</p>
      <p class="settings-warning">${demo ? 'This preview only simulates the removal.' : 'Connected apps will stop working.'}</p>
      <div id="settings-progress" role="status"></div>
      <div class="modal-actions"><button class="btn" data-close autofocus>Cancel</button>
        <button class="btn danger" id="settings-confirm">${title}</button>
      </div>
    </div>`,
    )
    const confirm = $('settings-confirm') as HTMLButtonElement
    const progress = $('settings-progress')
    const steps = (rows: any[] = []) =>
      `<ul class="settings-steps">${(rows ?? [])
        .map(
          (s) =>
            `<li class="${s.error ? 'error' : ''}">${s.error ? icon('CircleAlert', 16) : icon('Check', 16)}<span>${esc(s.what)}${s.error ? ' · ' + esc(s.error) : ''}</span></li>`,
        )
        .join('')}</ul>`
    dialog.querySelector<HTMLButtonElement>('.modal-actions [data-close]').focus()
    confirm.onclick = async () => {
      if (confirm.disabled) return
      confirm.disabled = true
      progress.textContent = 'Uninstalling SubsRelay…'
      try {
        const outcome = await post('uninstall', { mode: selected })
        if (demo) {
          if (confirm.isConnected)
            modal(
              'Uninstall preview',
              `${steps(outcome.steps)}<div class="modal-actions"><button class="btn" data-close>Done</button></div>`,
            )
          return
        }
        // The server now stops. Do not ask it for another page.
        closeModal()
        state.page = ''
        $('app').hidden = true
        document.title = 'SubsRelay is uninstalled'
        const gate = $('gate')
        gate.hidden = false
        gate.innerHTML = `<section class="card pad settings-gone" role="status">
          <img src="brand/mark.svg" alt="" width="36" height="36">
          <h1>SubsRelay is uninstalled</h1>
          ${steps([...(outcome.steps ?? []), { what: all ? `Removing ${outcome.data_dir} and ${outcome.program} as the server stops.` : `Removing ${outcome.program} as the server stops.` }])}
          <p>${all ? '' : `Settings, keys and usage remain in <code>${esc(outcome.data_dir)}</code>. `}You can reinstall from <a class="link" href="https://subsrelay.com/">subsrelay.com</a>.</p>
          <p class="muted">You can close this tab.</p>
        </section>`
      } catch (e) {
        if (!progress.isConnected) {
          if (e.message !== 'login required') toast(e.message, true)
          return
        }
        progress.innerHTML = `<p class="error">${esc(e.message)}</p>${steps(e.body?.steps)}`
        confirm.disabled = false
      }
    }
  }
}
