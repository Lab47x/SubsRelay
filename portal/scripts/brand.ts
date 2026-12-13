import { readFile, writeFile } from 'node:fs/promises'

const mark = await readFile('public/brand/mark.svg', 'utf8')
const wordmark = await readFile('public/brand/wordmark.svg', 'utf8')
const sans = await readFile(
  'node_modules/@fontsource-variable/dm-sans/files/dm-sans-latin-standard-normal.woff2',
)
const mono = await readFile(
  'node_modules/@fontsource/ibm-plex-mono/files/ibm-plex-mono-latin-400-normal.woff2',
)
const palette = [
  ['Signal', '#FF591F'],
  ['Action', '#CE3905'],
  ['Ink', '#1C1C1C'],
  ['Quiet', '#626262'],
  ['Paper', '#FCFBF8'],
  ['White', '#FFFFFF'],
  ['Success', '#08744F'],
  ['Danger', '#B02D24'],
]
const asset = (data: string) => 'data:image/svg+xml;base64,' + Buffer.from(data).toString('base64')
const licenses = await readFile('public/font-licenses.txt', 'utf8')
const page = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>SubsRelay · Brand kit</title>
<style>
@font-face{font-family:DM;src:url(data:font/woff2;base64,${sans.toString('base64')}) format('woff2');font-weight:100 1000}
@font-face{font-family:Plex;src:url(data:font/woff2;base64,${mono.toString('base64')}) format('woff2')}
*{box-sizing:border-box}
body{margin:0;background:#fcfbf8;color:#1c1c1c;font:16px/1.55 DM,Arial,sans-serif;letter-spacing:-.015em}
main{max-width:1100px;width:90%;margin:auto;padding:48px 0 90px}
header,.label,.links{display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}
header{padding-bottom:24px;border-bottom:1px solid #e3e1db}
header img{width:154px}
small,.label,code{font:13px Plex,monospace;color:#626262}
.label,header small{letter-spacing:.07em;text-transform:uppercase}
.label{margin:48px 0 16px}
h1,h2,p{margin:0}
h1,h2{font-weight:570;line-height:1.08;letter-spacing:-.055em}
h1{font-size:clamp(42px,6vw,78px);margin:60px 0 16px}
em{font:italic 1.06em Georgia,serif;letter-spacing:-.06em;color:#ef511b}
p{max-width:55ch;color:#626262}
.lockups,.color,.type{display:grid;grid-template-columns:2fr 1fr;gap:14px}
.lockups div{display:grid;place-items:center;min-height:210px;background:white;border-radius:18px;border:1px solid #e3e1db}
.lockups div:last-child{background:radial-gradient(#ffffff12 .8px,transparent 1px) center/16px 16px,#1c1c1c}
.lockups img{width:65%;max-width:360px}
.lockups div:last-child img{max-width:104px}
.color{grid-template-columns:repeat(4,1fr)}
.color div,.type{background:white;border:1px solid #e3e1db;border-radius:12px;padding:12px}
.color i{display:block;width:100%;height:68px;border:1px solid #0001;border-radius:7px;margin-bottom:10px}
b{font-weight:600}
.type{grid-template-columns:1fr 1fr;padding:28px;gap:28px}
h2{font-size:clamp(30px,4vw,46px);margin-bottom:18px}
.type code{display:block;margin:12px 0 18px;font-size:16px;color:#1c1c1c;overflow-wrap:anywhere}
.links{justify-content:flex-start;margin-top:20px}
a{color:white;background:#1c1c1c;border-radius:9px;padding:12px 20px;text-decoration:none;font-weight:550;font-size:14px}
a:hover{background:#ce3905}
@media(max-width:660px){.color{grid-template-columns:1fr 1fr}.lockups,.type{grid-template-columns:1fr}.lockups div{min-height:155px}}
@media print{main{padding:0;width:100%}*{print-color-adjust:exact}.links{display:none}.label{margin-top:24px}h1{margin-top:24px}.lockups div{min-height:155px}.type{break-inside:avoid}}
</style></head><body><main>
<header><img src="${asset(wordmark)}" alt="SubsRelay"><small>Brand kit / 01</small></header>
<h1>Many models. <em>One API.</em></h1>
<p>The two halves of the S trace a request and a response. Use the full name in navigation and the symbol wherever space is tight.</p>
<div class="label">01 / Identity</div><section class="lockups">
<div><img src="${asset(wordmark)}" alt="SubsRelay wordmark"></div><div><img src="${asset(mark)}" alt="S symbol"></div></section>
<div class="links"><a download="subsrelay-wordmark.svg" href="${asset(wordmark)}">Download wordmark</a>
<a download="subsrelay-mark.svg" href="${asset(mark)}">Download symbol</a></div>
<div class="label">02 / Colors</div><section class="color">${palette.map(([name, value]) => `<div><i style="background:${value}"></i><b>${name}</b><br><code>${value}</code></div>`).join('')}</section>
<div class="label">03 / Typography and voice</div><section class="type">
<div><h2>Start on <em>your machine.</em></h2><p>DM Sans carries the interface. Use italic Georgia sparingly for a short phrase in a headline.</p></div>
<div><small>IBM Plex Mono</small><code>http://localhost:8787/v1</code><p>Use monospace for code, addresses and status labels. Say where a change happens and when it will take effect.</p></div>
</section>
</main><template id="font-licenses">${licenses.replaceAll('<', '&lt;')}</template></body></html>`
await writeFile('brand-kit.html', page)
