// Keep the shipped UI offline and compatible with agid's same-origin CSP.
const fs = require('node:fs')
const path = require('node:path')
const { stripTypeScriptTypes } = require('node:module')
process.chdir(path.resolve(__dirname, '..'))
const preview = process.argv.includes('--preview')
const embed = process.argv.includes('--embed')
if (preview && embed) throw Error('Sample data cannot be embedded in agid.')
const target = embed ? '../internal/dashboard/static' : preview ? 'preview' : 'dist'
const brand = process.env.BRAND_DIR || '../brand'
if (embed && !fs.existsSync('../internal/dashboard/dashboard.go'))
  throw Error('Run embed inside the SubsRelay checkout')
fs.mkdirSync(target, { recursive: true })
if (!embed) {
  fs.mkdirSync(target + '/brand', { recursive: true })
  for (const file of ['theme.js', 'tokens.css', 'fonts.css', 'fonts', 'mark.svg'])
    fs.cpSync(path.join(brand, file), path.join(target, 'brand', file), { recursive: true })
}
const files = fs.readdirSync('src').sort()
const read = (f) => fs.readFileSync('src/' + f, 'utf8')
const styles = ['base.css', ...files.filter((f) => f.endsWith('.css') && f !== 'base.css')]
  .map(read)
  .join('\n')
const source = [
  'core.ts',
  ...files.filter((f) => f.endsWith('.ts') && !['core.ts', 'shell.ts', 'demo.ts'].includes(f)),
  ...(preview ? ['demo.ts'] : []),
  'shell.ts',
]
const js = source.map((f) => '// ' + f + '\n' + stripTypeScriptTypes(read(f))).join('\n;\n')
const code =
  '"use strict";\n(() => {\nconst demo = ' +
  preview +
  ';\nconst glyphs = ' +
  read('icons.json').trim() +
  ';\n' +
  js +
  '\n})();\n'
new Function(code) // Fail on accidental duplicate declarations before replacing embedded files.
fs.writeFileSync(target + '/app.js', code)
fs.writeFileSync(target + '/index.html', read('index.html'))
fs.writeFileSync(target + '/style.css', styles)
console.log('Built ' + target + ' (' + (preview ? 'simulated data' : 'agid API') + ')')
