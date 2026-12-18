const fs = require('node:fs')
const path = require('node:path')
const icons = require('lucide')
process.chdir(path.resolve(__dirname, '../src'))
const text = fs
  .readdirSync('.')
  .filter((f) => f.endsWith('.ts'))
  .map((f) => fs.readFileSync(f, 'utf8'))
  .join('\n')
const out = {}
for (const name of [...new Set(text.match(/\b[A-Z][a-zA-Z0-9]*\b/g))].sort()) {
  if (Array.isArray(icons[name]))
    out[name] = icons[name]
      .map(
        ([tag, attrs]) =>
          '<' +
          tag +
          ' ' +
          Object.entries(attrs)
            .map(([k, v]) => k + '="' + v + '"')
            .join(' ') +
          '/>',
      )
      .join('')
}
for (const [, name] of text.matchAll(/(?:icon|empty)\(['"]([A-Z]\w+)['"]/g))
  if (!out[name]) throw Error('Missing icon ' + name)
fs.writeFileSync('icons.json', JSON.stringify(out, null, 2) + '\n')
