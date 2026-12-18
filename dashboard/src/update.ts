async function loadVersion() {
  const info = (versionInfo = await api('version'))
  renderService(true)
  const bar = $('update')
  let later = ''
  try {
    later = localStorage.getItem('subsrelay-update-later') || ''
  } catch {}
  if (!info.update || later === info.update) return
  bar.hidden = false
  bar.innerHTML = `<div class="between wrap"><div><strong>SubsRelay ${esc(info.update)} is available</strong>
  <p id="update-text" aria-live="polite">${info.can_update ? 'The update restarts agid and keeps your keys and settings.' : 'Run this command on this machine to install the new version.'}</p></div>
  <div class="row wrap"><button class="btn sm" id="copy-update"><code>${esc(info.command)}</code>${icon('Copy', 14)}</button>
  <button class="btn sm" id="later">Not now</button>${info.can_update ? '<button class="btn primary sm" id="update-now">Update now</button>' : ''}</div></div>`
  $('copy-update').onclick = () => copy(info.command)
  $('later').onclick = () => {
    try {
      localStorage.setItem('subsrelay-update-later', info.update)
    } catch {}
    bar.hidden = true
  }
  if (!info.can_update) return
  $('update-now').onclick = async () => {
    const say = (v: string) => ($('update-text').textContent = v)
    const busy = (on: boolean) => bar.querySelectorAll('button').forEach((b) => (b.disabled = on))
    busy(true)
    say('Downloading and verifying the update…')
    try {
      const r = await post('update')
      if (!r.restarting) {
        say('Installed ' + r.version + '. Restart SubsRelay where it runs with agid serve.')
        $('update-now').hidden = true
        return
      }
      say('Waiting for agid to restart…')
      const until = Date.now() + 90000
      while (Date.now() < until) {
        await new Promise((resolve) => setTimeout(resolve, 1000))
        try {
          if ((await api('version', { signal: AbortSignal.timeout(3500) })).version === r.version)
            return location.reload()
        } catch (err) {
          if (err.message === 'login required') return
        }
      }
      say('The server has not returned yet. Run agid service status to check it.')
    } catch (err) {
      say(err.message)
    } finally {
      busy(false)
    }
  }
}
