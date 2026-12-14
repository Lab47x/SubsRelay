import { useState, type ReactNode } from 'react'
import { Braces, SquareTerminal, Pause, Play } from 'lucide-react'

export function Claude() {
  const radii = [11, 9, 12, 9, 12, 10, 12, 9, 12, 10, 12, 10, 11, 9, 12, 10]
  return (
    <svg viewBox="0 0 26 26" fill="#da7554">
      {radii.map((r, i) => (
        <path
          key={i}
          transform={`rotate(${(i * 360) / radii.length} 13 13)`}
          d={`M11.3 13 12.3 ${13 - r}l1.63 -.35L14.4 13Z`}
        />
      ))}
    </svg>
  )
}
export function OpenAI() {
  return (
    <svg
      viewBox="0 0 32 32"
      stroke="currentColor"
      fill="none"
      strokeWidth="1.85"
      strokeLinejoin="round"
      strokeLinecap="round"
    >
      {Array.from({ length: 6 }, (_, i) => (
        <path
          key={i}
          transform={`rotate(${60 * i},16,16)`}
          d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"
        />
      ))}
    </svg>
  )
}
export function Gemini() {
  return (
    <svg viewBox="0 0 24 24">
      <defs>
        <linearGradient id="gem" x1=".18" y1=".1" x2=".72" y2=".85">
          <stop stopColor="#ed4a46" />
          <stop offset=".26" stopColor="#f7b832" />
          <stop offset=".47" stopColor="#37b86d" />
          <stop offset=".7" stopColor="#3289ff" />
          <stop offset="1" stopColor="#775cee" />
        </linearGradient>
      </defs>
      <path
        fill="url(#gem)"
        d="M12 0C13.1 7.4 16.6 10.9 24 12 16.6 13.1 13.1 16.6 12 24 10.9 16.6 7.4 13.1 0 12 7.4 10.9 10.9 7.4 12 0Z"
      />
    </svg>
  )
}
export function Ollama() {
  return (
    <svg
      viewBox="0 0 28 28"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M7 10C5 6 6 1 7.9 1.1c1.7-.2 2.7 3.1 2.7 5.5 1.8-.6 5-.6 6.8 0 0-2.4 1-5.7 2.7-5.5C22 1 23 6 21 10c2 1.7 3 4.5 2.5 7.2.8 3.9-2.7 7.8-9.5 7.8s-10.3-3.9-9.5-7.8C4 14.5 5 11.7 7 10Z" />
      <ellipse cx="14" cy="19.4" rx="5" ry="3.65" />
      <path d="M9 14h.1m9.8 0h.1M13 18.4h2L14 19v1" strokeWidth="2.2" />
    </svg>
  )
}
export function N8n() {
  return (
    <svg viewBox="0 0 34 26" fill="none" stroke="#f04869" strokeWidth="2.6">
      <path d="M7 15h3m6.3 0c4 0 2.6-9.7 6-9.7h5M16 15c3.9 0 2.6 6 6 6h1" />
      <circle cx="4" cy="15" r="3" />
      <circle cx="13.5" cy="15" r="3" />
      <circle cx="30" cy="5.3" r="3" />
      <circle cx="26" cy="21" r="3" />
    </svg>
  )
}
export function OpenCode() {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor">
      <path fillRule="evenodd" d="M2 1h20v22H2zm5 5v12h10V6z" />
      <path fill="#aaa9a9" d="M7 9h10v9H7z" />
    </svg>
  )
}
export function GoogleMark() {
  return (
    <svg viewBox="0 0 24 24" width="20" height="20">
      <path fill="#4285f4" d="M23 12.3q0-1.2-.2-2.3H12v4.5h6.2q-.4 2.2-2.3 3.4l3.6 2.8q3.5-3.2 3.5-8.4" />
      <path
        fill="#34a853"
        d="M12 23.2q4.5 0 7.6-2.6l-3.7-2.8c-3.4 2.2-8.6 1.2-10.2-3.6H2v2.9Q5.1 23.2 12 23.2"
      />
      <path fill="#fbbc05" d="M5.7 14.2a6.9 6.9 0 0 1 0-4.4V7H2a11.1 11.1 0 0 0 0 10.1z" />
      <path fill="#ea4335" d="M2 7l3.7 2.8c1.4-4.4 6.8-6.1 10.6-2.6l3.3-3.3A11.2 11.2 0 0 0 2 7" />
    </svg>
  )
}
export function GithubMark() {
  return (
    <svg viewBox="0 0 24 24" width="20" height="20" fill="currentColor">
      <path d="M12 .8a11.4 11.4 0 0 0-3.6 22.3c.6.1.8-.2.8-.5v-2.2c-3.2.7-3.9-1.3-3.9-1.3-.5-1.4-1.3-1.7-1.3-1.7-1-.7.1-.7.1-.7 1.2.1 1.8 1.2 1.8 1.2 1 1.8 2.8 1.3 3.4 1 .1-.8.4-1.3.7-1.5-2.5-.3-5.2-1.3-5.2-5.7 0-1.3.5-2.3 1.2-3.1-.1-.3-.5-1.5.1-3.1 0 0 1-.3 3.1 1.2a11 11 0 0 1 5.8 0C17.2 5.2 18 5.5 18 5.5c.7 1.6.3 2.8.1 3.1.8.8 1.2 1.8 1.2 3.1 0 4.4-2.7 5.4-5.2 5.7.4.4.8 1.1.8 2.2v3c0 .3.2.6.8.5A11.4 11.4 0 0 0 12 .8Z" />
    </svg>
  )
}

const sources: [string, ReactNode][] = [
  ['Claude', <Claude />],
  ['ChatGPT', <OpenAI />],
  ['Google', <Gemini />],
  ['Local models', <Ollama />],
]
const apps: [string, ReactNode][] = [
  ['n8n', <N8n />],
  ['OpenCode', <OpenCode />],
  ['Scripts', <SquareTerminal />],
  ['Your app', <Braces />],
]

function Endpoints({ right = false }: { right?: boolean }) {
  return (
    <div className={right ? 'endpoints apps' : 'endpoints'}>
      <div className="overline">{right ? 'Your apps' : 'Your models'}</div>
      {(right ? apps : sources).map(([name, logo]) => (
        <div className="port" key={name}>
          <i aria-hidden="true">{logo}</i>
          <span>{name}</span>
        </div>
      ))}
    </div>
  )
}

// The two halves stretch independently while pins stay aligned with the chip.
const paths = [
  'M0 26 H110 Q122 26 132 36 L178 82 Q188 92 200 92 H320',
  'M0 94 H64 Q76 94 86 104 L88 106 Q98 116 110 116 H320',
  'M0 162 H64 Q76 162 86 152 L88 150 Q98 140 110 140 H320',
  'M0 230 H110 Q122 230 132 220 L178 174 Q188 164 200 164 H320',
]
function Traces({ right = false }: { right?: boolean }) {
  return (
    <svg
      className={right ? 'traces output' : 'traces'}
      viewBox="0 0 320 256"
      preserveAspectRatio="none"
      aria-hidden="true"
      fill="none"
    >
      {paths.map((d, i) => (
        <g key={i}>
          <path d={d} className="wire" />
          <path
            d={d}
            className="beam"
            pathLength="100"
            style={{ animationDelay: `${[-2.2, -0.65, -3, -1.44][i] - (right ? 1.6 : 0)}s` }}
          />
          <path
            d={d}
            className="packet"
            pathLength="100"
            style={{ animationDelay: `${[-2.2, -0.65, -3, -1.44][i] - (right ? 1.6 : 0)}s` }}
          />
        </g>
      ))}
    </svg>
  )
}
export function Flow() {
  const [paused, set] = useState(false)
  return (
    <figure
      className={'flow' + (paused ? ' paused' : '')}
      aria-label="Claude, ChatGPT, Google and local models flow through SubsRelay to n8n, OpenCode, scripts and your own apps."
    >
      <div className="circuit">
        <Endpoints />
        <Traces />
        <div className="hub">
          <div className="socket" aria-hidden="true" />
          <div className="chip">
            <i />
            <i />
            <i />
            <i />
            <img src="/brand/mark.svg" width="64" height="64" alt="" />
            <b>SubsRelay</b>
          </div>
          <span className="address">
            <span className="dot" />
            localhost:8787/v1
          </span>
        </div>
        <Traces right />
        <Endpoints right />
      </div>
      <button
        type="button"
        className="pause icon"
        title={paused ? 'Play animation' : 'Pause animation'}
        aria-label={paused ? 'Play animation' : 'Pause animation'}
        onClick={() => set(!paused)}
      >
        {paused ? <Play size={14} /> : <Pause size={14} />}
      </button>
    </figure>
  )
}
