// Building blocks for documentation pages: code with copy buttons and language tabs, terminals,
// numbered steps, callouts, cards and section headings. Pages are prerendered, so everything here
// renders the same on the server and in the browser; choices such as the code language are applied
// after hydration.
import { useEffect, useState, type ReactNode } from 'react'
import { ArrowRight, CircleAlert, Info, Lightbulb, Terminal as TerminalIcon } from 'lucide-react'
import { CopyButton } from '../ui'

// ---- code highlighting ----

// A small highlighter for the languages the docs use. Each rule is a class and a pattern; the first
// rule that matches at a position wins, so more specific rules come first.
type Rule = [className: string, pattern: string]
const str = `"(?:[^"\\\\\\n]|\\\\.)*"|'(?:[^'\\\\\\n]|\\\\.)*'`
const num = String.raw`\b\d+(?:\.\d+)?\b`
const words = (list: string) => String.raw`\b(?:${list.split(' ').join('|')})\b`
const shell: Rule[] = [
  ['com', String.raw`(?<=^|\s)#[^\n]*`],
  ['str', str],
  ['var', String.raw`\$env:[A-Za-z_]\w*|\$\{?[A-Za-z_]\w*\}?`],
  ['flag', String.raw`(?<=\s)--?[A-Za-z][\w-]*`],
]
const rules: Record<string, Rule[]> = {
  sh: shell,
  powershell: shell,
  python: [
    ['com', String.raw`#[^\n]*`],
    ['str', `"""[\\s\\S]*?"""|` + str],
    [
      'key',
      words('from import as def return for in if else elif with await async class print True False None'),
    ],
    ['num', num],
  ],
  js: [
    ['com', String.raw`//[^\n]*`],
    ['str', str + '|`(?:[^`\\\\]|\\\\.)*`'],
    [
      'key',
      words(
        'import from export default const let await async for of new return function if else true false null',
      ),
    ],
    ['num', num],
  ],
  json: [
    ['prop', `"(?:[^"\\\\\\n]|\\\\.)*"(?=\\s*:)`],
    ['str', str],
    ['key', words('true false null')],
    ['num', num],
  ],
  yaml: [
    ['com', String.raw`(?<=^|\s)#[^\n]*`],
    ['prop', String.raw`^[ \t]*-?[ \t]*[\w.$-]+(?=:)`],
    ['str', str],
    ['key', words('true false null')],
    ['num', num],
  ],
  toml: [
    ['com', String.raw`#[^\n]*`],
    ['prop', String.raw`^[ \t]*\[[^\]\n]+\]|^[ \t]*[\w.-]+(?=[ \t]*=)`],
    ['str', str],
    ['key', words('true false')],
    ['num', num],
  ],
}
rules.ts = rules.js
rules.text = []
const compiled = new Map<string, RegExp>()
export function highlight(code: string, lang: string): ReactNode[] {
  const list = rules[lang] ?? []
  if (!list.length) return [code]
  let re = compiled.get(lang)
  if (!re) {
    re = new RegExp(list.map(([, p]) => `(${p})`).join('|'), 'gm')
    compiled.set(lang, re)
  }
  const out: ReactNode[] = []
  let last = 0
  for (const m of code.matchAll(re)) {
    const i = m.index!
    if (!m[0]) continue
    if (i > last) out.push(code.slice(last, i))
    const rule = m.slice(1).findIndex((g) => g !== undefined)
    out.push(
      <span className={'tok-' + list[rule][0]} key={i}>
        {m[0]}
      </span>,
    )
    last = i + m[0].length
  }
  if (last < code.length) out.push(code.slice(last))
  return out
}

const langNames: Record<string, string> = {
  sh: 'Shell',
  powershell: 'PowerShell',
  python: 'Python',
  js: 'JavaScript',
  ts: 'TypeScript',
  json: 'JSON',
  yaml: 'YAML',
  toml: 'TOML',
  text: 'Text',
}

// One block of code with a title bar and a copy button. `title` is usually a file name.
export function Code({ code, lang = 'sh', title }: { code: string; lang?: string; title?: string }) {
  return (
    <figure className="code">
      <figcaption>
        <span>{title ?? langNames[lang] ?? lang}</span>
        <CopyButton value={code} label="Copy code" />
      </figcaption>
      <pre>
        <code>{highlight(code, lang)}</code>
      </pre>
    </figure>
  )
}

// Several versions of one example, such as curl, Python and Node.js. The reader's choice is kept in
// this browser and shared by every tab group that offers it, like the language picker in API docs.
const langKey = 'subsrelay-docs-tab'
// A browser that blocks site data throws on any use of localStorage; the choice then lasts until reload.
const savedTab = () => {
  try {
    return localStorage.getItem(langKey)
  } catch {
    return null
  }
}
export type Tab = { label: string; code: string; lang?: string; title?: string }
export function CodeTabs({ tabs }: { tabs: Tab[] }) {
  const [active, set] = useState(tabs[0].label)
  useEffect(() => {
    const apply = () => {
      const saved = savedTab()
      if (saved && tabs.some((t) => t.label === saved)) set(saved)
    }
    apply()
    window.addEventListener('docs-tab', apply)
    return () => window.removeEventListener('docs-tab', apply)
  }, [tabs])
  const tab = tabs.find((t) => t.label === active) ?? tabs[0]
  return (
    <figure className="code">
      <figcaption>
        <span role="tablist" aria-label="Choose a version">
          {tabs.map((t) => (
            <button
              type="button"
              role="tab"
              key={t.label}
              aria-selected={t === tab}
              onClick={() => {
                set(t.label)
                try {
                  localStorage.setItem(langKey, t.label)
                } catch {
                  // Private windows may refuse storage; the choice then lasts until reload.
                }
                window.dispatchEvent(new Event('docs-tab'))
              }}
            >
              {t.label}
            </button>
          ))}
        </span>
        {tab.title && <span className="file">{tab.title}</span>}
        <CopyButton value={tab.code} label="Copy code" />
      </figcaption>
      <pre role="tabpanel" aria-label={tab.label}>
        <code>{highlight(tab.code, tab.lang ?? 'sh')}</code>
      </pre>
    </figure>
  )
}

// A terminal session: commands with a prompt, then what they print. Copy takes only the commands.
export type Line = { cmd: string } | { out: string }
export function Terminal({
  lines,
  title = 'Terminal',
  windows = false,
}: {
  lines: Line[]
  title?: string
  windows?: boolean
}) {
  const commands = lines.flatMap((l) => ('cmd' in l ? [l.cmd] : [])).join('\n')
  return (
    <figure className="code terminal">
      <figcaption>
        <span>
          <TerminalIcon size={15} /> {title}
        </span>
        {commands && <CopyButton value={commands} label="Copy commands" />}
      </figcaption>
      <pre>
        <code>
          {lines.map((l, i) =>
            'cmd' in l ? (
              <span className="cmd" key={i}>
                <span className="prompt" aria-hidden="true">
                  {windows ? 'PS> ' : '$ '}
                </span>
                {highlight(l.cmd, windows ? 'powershell' : 'sh')}
                {'\n'}
              </span>
            ) : (
              <span className="out" key={i}>
                {l.out}
                {'\n'}
              </span>
            ),
          )}
        </code>
      </pre>
    </figure>
  )
}

// ---- page structure ----

// A section heading with a link to itself. The page's "On this page" list is built from these.
export function H2({ id, children }: { id: string; children: ReactNode }) {
  return (
    <h2 id={id}>
      {children}
      <a className="anchor" href={'#' + id} aria-label="Link to this section">
        #
      </a>
    </h2>
  )
}

// Numbered steps joined by a line. Each step's heading can be linked to.
export function Steps({ children }: { children: ReactNode }) {
  return <ol className="steps-list">{children}</ol>
}
export function Step({ title, id, children }: { title: ReactNode; id?: string; children: ReactNode }) {
  return (
    <li>
      <h3 id={id}>{title}</h3>
      {children}
    </li>
  )
}

const calloutIcons = { note: Info, tip: Lightbulb, warning: CircleAlert }
export function Callout({
  kind = 'note',
  title,
  children,
}: {
  kind?: keyof typeof calloutIcons
  title?: string
  children: ReactNode
}) {
  const Icon = calloutIcons[kind]
  return (
    <aside className={'callout ' + kind}>
      <Icon size={19} aria-hidden="true" />
      <div>
        {title && <strong>{title}</strong>}
        {children}
      </div>
    </aside>
  )
}

export function Cards({ children, columns = 2 }: { children: ReactNode; columns?: 2 | 3 }) {
  return <div className={'cards cols-' + columns}>{children}</div>
}
export function Card({
  href,
  title,
  icon,
  children,
}: {
  href: string
  title: string
  icon?: ReactNode
  children?: ReactNode
}) {
  return (
    <a className="card" href={href}>
      {icon && <span className="card-icon">{icon}</span>}
      <strong>{title}</strong>
      {children && <span>{children}</span>}
      <ArrowRight size={16} className="go" aria-hidden="true" />
    </a>
  )
}

// The three settings almost every app asks for, each with a copy button.
export function Settings({ rows }: { rows: [label: string, value: string, note?: string][] }) {
  return (
    <dl className="settings">
      {rows.map(([label, value, note]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>
            <code>{value}</code>
            <CopyButton value={value} label={'Copy ' + label.toLowerCase()} />
            {note && <small>{note}</small>}
          </dd>
        </div>
      ))}
    </dl>
  )
}

// A screenshot or diagram with a caption.
export function Figure({ children, caption }: { children: ReactNode; caption: ReactNode }) {
  return (
    <figure className="figure">
      {children}
      <figcaption>{caption}</figcaption>
    </figure>
  )
}

// Screenshots in a plain browser frame. The files in src/docs/images are served at /docs/images/
// and are twice the width and height given here, for sharp screens. Choosing one opens it full size.
type ShotProps = {
  name: string
  alt: string
  width: number
  height: number
  address: string
  caption: ReactNode
}
function Frame({ name, alt, width, height, address }: ShotProps) {
  const src = '/docs/images/' + name + '.webp'
  return (
    <a className="shot-frame" href={src} aria-label={alt + ' (open full size)'}>
      <span className="shot-bar" aria-hidden="true">
        <i />
        <i />
        <i />
        <span>{address}</span>
      </span>
      <img src={src} alt={alt} width={width} height={height} loading="lazy" decoding="async" />
    </a>
  )
}
const note = <span className="shot-note">Example data.</span>
export function Shot({ narrow, ...shot }: ShotProps & { narrow?: boolean }) {
  return (
    <figure className={'figure shot' + (narrow ? ' narrow' : '')}>
      <Frame {...shot} />
      <figcaption>
        {shot.caption} {note}
      </figcaption>
    </figure>
  )
}

// Several screenshots of one app, one at a time, with a tab for each page.
export function ShotTabs({ label, shots }: { label: string; shots: (ShotProps & { tab: string })[] }) {
  const [active, set] = useState(0)
  const shot = shots[active]
  return (
    <figure className="figure shot">
      <div className="shot-tabs" role="tablist" aria-label={label}>
        {shots.map((s, i) => (
          <button type="button" role="tab" key={s.tab} aria-selected={i === active} onClick={() => set(i)}>
            {s.tab}
          </button>
        ))}
      </div>
      <div role="tabpanel" aria-label={shot.tab}>
        <Frame {...shot} />
      </div>
      <figcaption>
        {shot.caption} {note}
      </figcaption>
    </figure>
  )
}
