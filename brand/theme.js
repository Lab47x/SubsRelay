// SubsRelay's light and dark themes, shared by the website, docs, portal and local dashboard. It runs
// in <head>, before the page paints, and sets data-theme on <html> (brand/tokens.css has the colours):
// the theme the visitor picked, or else the system setting, which it keeps following until they pick.
// The pick is a cookie shared by every subsrelay.com host, holding only "light" or "dark".
// window.subsrelayTheme.pick(theme) is what a theme button calls.
;(function () {
  var root = document.documentElement
  var system = matchMedia('(prefers-color-scheme: dark)')
  var domain = /(^|\.)subsrelay\.com$/.test(location.hostname) ? '; Domain=subsrelay.com' : ''
  var secure = location.protocol === 'https:' ? '; Secure' : ''
  function saved() {
    var match = /(?:^|; )subsrelay_theme=(light|dark)(?:;|$)/.exec(document.cookie)
    return match && match[1]
  }
  function apply() {
    root.setAttribute('data-theme', saved() || (system.matches ? 'dark' : 'light'))
  }
  apply()
  if (system.addEventListener) system.addEventListener('change', apply)
  window.subsrelayTheme = {
    // Picking the system's own theme forgets the pick, so the page follows the system again.
    pick: function (theme) {
      var keep = theme !== (system.matches ? 'dark' : 'light')
      document.cookie =
        'subsrelay_theme=' + (keep ? theme : '') + '; Path=/; Max-Age=' + (keep ? 31536000 : 0) +
        '; SameSite=Lax' + domain + secure
      apply()
    },
  }
})()
