import { readFile } from 'node:fs/promises'

// The shared brand folder at the repository root.
export const brandDir = new URL('../../brand/', import.meta.url)
const read = (file: string) => readFile(new URL(file, brandDir))

export type Tokens = { light: Record<string, string>; dark: Record<string, string> }

// Colour tokens written as plain hex in tokens.css: the light set from :root and the dark set from
// the data-theme='dark' block. Mixes and other values are left out.
export const darkSelector = ":root[data-theme='dark'] {"
export function parseTokens(css: string): Tokens {
  const dark = css.indexOf(darkSelector)
  if (dark < 0) throw new Error('tokens.css has no ' + darkSelector + ' block')
  const pick = (part: string) =>
    Object.fromEntries(
      [...part.matchAll(/--([a-z0-9-]+):\s*(#[0-9a-f]{6});/g)].map(([, name, value]) => [name, value]),
    )
  return { light: pick(css.slice(0, dark)), dark: pick(css.slice(dark)) }
}

// Display names for the core palette, in the order the brand kit shows them. Action text differs
// from Action only in the dark set.
export const core = {
  signal: 'Signal',
  action: 'Action',
  ink: 'Ink',
  quiet: 'Quiet',
  paper: 'Paper',
  panel: 'White',
  line: 'Line',
  success: 'Success',
  danger: 'Danger',
  focus: 'Focus',
  'action-text': 'Action text',
}

export async function renderBrand() {
  const css = await read('tokens.css').then(String)
  const tokens = parseTokens(css)
  const json = JSON.stringify(tokens, null, 2) + '\n'
  const mark = await read('mark.svg')
  const wordmark = await read('wordmark.svg')
  const sans = await read('fonts/dm-sans-latin-standard-normal.woff2')
  const mono = await read('fonts/ibm-plex-mono-latin-400-normal.woff2')
  const licenses = await read('fonts/LICENSES.txt').then(String)
  const asset = (data: Buffer) => 'data:image/svg+xml;base64,' + data.toString('base64')
  const swatches = (set: Record<string, string>, skip: string[] = []) =>
    Object.entries(core)
      .filter(([token]) => set[token] && !skip.includes(token))
      .map(
        ([token, name]) =>
          `<div><i style="background:${set[token]}"></i><b>${name}</b><br><code>${set[token].toUpperCase()}</code></div>`,
      )
      .join('')
  // The dark section overrides the page's tokens locally so its cards render dark too.
  const dark = { ...tokens.light, ...tokens.dark }
  const darkVars = Object.entries(tokens.dark)
    .map(([token, value]) => `--${token}:${value}`)
    .join(';')
  const html = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>SubsRelay · Brand kit</title>
<style>
${css.replace(/\/\*[\s\S]*?\*\/\n?/g, '').trim()}
@font-face{font-family:DM;src:url(data:font/woff2;base64,${sans.toString('base64')}) format('woff2');font-weight:100 1000}
@font-face{font-family:Plex;src:url(data:font/woff2;base64,${mono.toString('base64')}) format('woff2')}
*{box-sizing:border-box}
body{margin:0;background:var(--paper);color:var(--ink);font:16px/1.55 DM,Arial,sans-serif;letter-spacing:-.015em}
main{max-width:1100px;width:90%;margin:auto;padding:48px 0 90px}
header,.label,.links{display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}
header{padding-bottom:24px;border-bottom:1px solid var(--line)}
header img{width:154px}
small,.label,code{font:13px Plex,monospace;color:var(--quiet)}
.label,header small{letter-spacing:.07em;text-transform:uppercase}
.label{margin:48px 0 16px}
h1,h2,p{margin:0}
h1,h2{font-weight:570;line-height:1.08;letter-spacing:-.055em}
h1{font-size:clamp(42px,6vw,78px);margin:60px 0 16px}
em{font:italic 1.06em Georgia,serif;letter-spacing:-.06em;color:var(--signal-strong)}
p{max-width:55ch;color:var(--quiet)}
.lockups,.color,.type{display:grid;grid-template-columns:2fr 1fr;gap:14px}
.lockups div{display:grid;place-items:center;min-height:210px;background:var(--panel);border-radius:18px;border:1px solid var(--line)}
.lockups div:last-child{background:radial-gradient(color-mix(in srgb,white 7%,transparent) .8px,transparent 1px) center/16px 16px,var(--ink)}
.lockups img{width:65%;max-width:360px}
.lockups div:last-child img{max-width:104px}
.color{grid-template-columns:repeat(auto-fill,minmax(150px,1fr))}
.color div,.type{background:var(--panel);color:var(--ink);border:1px solid var(--line);border-radius:12px;padding:12px}
.color i{display:block;width:100%;height:68px;border:1px solid color-mix(in srgb,black 7%,transparent);border-radius:7px;margin-bottom:10px}
b{font-weight:600}
.type{grid-template-columns:1fr 1fr;padding:28px;gap:28px}
h2{font-size:clamp(30px,4vw,46px);margin-bottom:18px}
.type code{display:block;margin:12px 0 18px;font-size:16px;color:var(--ink);overflow-wrap:anywhere}
.links{justify-content:flex-start;margin-top:20px}
a{color:white;background:var(--ink);border-radius:9px;padding:12px 20px;text-decoration:none;font-weight:550;font-size:14px}
a:hover{background:var(--action)}
@media(max-width:660px){.lockups,.type{grid-template-columns:1fr}.lockups div{min-height:155px}}
@media print{main{padding:0;width:100%}*{print-color-adjust:exact}.links{display:none}.label{margin-top:24px}h1{margin-top:24px}.lockups div{min-height:155px}.type{break-inside:avoid}}
</style></head><body><main>
<header><img src="${asset(wordmark)}" alt="SubsRelay"><small>Brand kit / 02</small></header>
<h1>Many models. <em>One API.</em></h1>
<p>The two halves of the S trace a request and a response. Use the full name in navigation and the symbol wherever space is tight.</p>
<div class="label">01 / Identity</div><section class="lockups">
<div><img src="${asset(wordmark)}" alt="SubsRelay wordmark"></div><div><img src="${asset(mark)}" alt="S symbol"></div></section>
<div class="links"><a download="subsrelay-wordmark.svg" href="${asset(wordmark)}">Download wordmark</a>
<a download="subsrelay-mark.svg" href="${asset(mark)}">Download symbol</a></div>
<div class="label">02 / Colors</div><section class="color">${swatches(tokens.light, ['action-text'])}</section>
<div class="label">03 / Dark theme</div><section class="color" style="${darkVars}">${swatches(dark)}</section>
<div class="label">04 / Typography and voice</div><section class="type">
<div><h2>Start on <em>your machine.</em></h2><p>DM Sans carries the interface. Use italic Georgia sparingly for a short phrase in a headline.</p></div>
<div><small>IBM Plex Mono</small><code>http://localhost:8787/v1</code><p>Use monospace for code, addresses and status labels. Say where a change happens and when it will take effect.</p></div>
</section>
</main><template id="font-licenses">${licenses.replaceAll('<', '&lt;')}</template></body></html>
`
  return { json, html }
}
