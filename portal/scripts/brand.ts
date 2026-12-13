import { writeFile } from 'node:fs/promises'
import { brandDir, renderBrand } from './brand-kit'

// Regenerates the files in ../brand that are built from tokens.css.
const { json, html } = await renderBrand()
await writeFile(new URL('tokens.json', brandDir), json)
await writeFile(new URL('brand-kit.html', brandDir), html)
