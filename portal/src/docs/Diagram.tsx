// A static picture of where SubsRelay sits: your models on the left, the SubsRelay app on your
// computer in the middle, your apps on the right (design.md: models → agid → apps). It shows the
// parts, not live traffic, and reads as a list for screen readers.
import {
  Bot,
  Cloud,
  CodeXml,
  Container,
  Globe,
  KeyRound,
  Laptop,
  LayoutDashboard,
  MessagesSquare,
  PanelsTopLeft,
  ShieldCheck,
  SquareTerminal,
  Wifi,
} from 'lucide-react'
import type { CSSProperties, ReactNode } from 'react'
import { Claude, Gemini, N8n, OpenAI, Ollama } from '../Flow'
import { cloudOpen, dockerImage } from '../shared'

// Five on each side, so the two columns line up card for card. Keep each second line short enough to
// fit on one line at the docs' width (the browser test checks).
const models: [ReactNode, string, string][] = [
  [<Claude />, 'Claude', 'Claude Code'],
  [<OpenAI />, 'ChatGPT', 'Codex or sign-in'],
  [<Gemini />, 'Google', 'Antigravity'],
  [<Globe />, 'OpenRouter', 'Any hosted model'],
  [<Ollama />, 'Local models', 'Ollama, LM Studio'],
]
const apps: [ReactNode, string, string][] = [
  [<N8n />, 'n8n', 'Workflows and agents'],
  [<SquareTerminal />, 'Coding agents', 'Cline, Aider, Goose'],
  [<PanelsTopLeft />, 'Editors', 'Zed, VS Code'],
  [<CodeXml />, 'Your code', 'OpenAI SDKs'],
  [<MessagesSquare />, 'Chat apps', 'Open WebUI'],
]

function Column({ title, rows }: { title: string; rows: [ReactNode, string, string][] }) {
  return (
    <div className="dg-col">
      <div className="overline">{title}</div>
      <ul style={{ '--n': rows.length } as CSSProperties}>
        {rows.map(([logo, name, via]) => (
          <li key={name}>
            <span className="dg-logo" aria-hidden="true">
              {logo}
            </span>
            <span>
              <strong>{name}</strong>
              <small>{via}</small>
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}

// The lines between a column and the hub: a stub for each card, a spine joining them, and one line to
// the hub. Its rows match the column's, so each stub meets the middle of its card.
function Wire({ n, side }: { n: number; side: 'in' | 'out' }) {
  return (
    <div className={'dg-wire ' + side} aria-hidden="true" style={{ '--n': n } as CSSProperties}>
      {Array.from({ length: n }, (_, i) => (
        <i key={i} />
      ))}
      <b />
    </div>
  )
}

export function Architecture() {
  return (
    <figure className="diagram arch">
      <div className="dg">
        <Column title="Your models" rows={models} />
        <Wire n={models.length} side="in" />
        <div className="dg-hub">
          <div className="overline">On your computer</div>
          <div className="dg-chip">
            <img src="/brand/mark.svg" width="34" height="34" alt="" />
            <strong>SubsRelay</strong>
            <code>127.0.0.1:8787/v1</code>
          </div>
        </div>
        <Wire n={apps.length} side="out" />
        <Column title="Your apps" rows={apps} />
        <ul className="dg-features">
          <li>
            <KeyRound size={15} aria-hidden="true" /> A key for each app
          </li>
          <li>
            <ShieldCheck size={15} aria-hidden="true" /> Profiles set limits
          </li>
          <li>
            <LayoutDashboard size={15} aria-hidden="true" /> Local dashboard
          </li>
          <li>
            <Bot size={15} aria-hidden="true" /> Uses the official CLIs
          </li>
        </ul>
      </div>
      <figcaption>
        Your apps call one OpenAI-compatible address on your computer. SubsRelay checks the app’s key, then
        runs the request on the model you picked, through that provider’s own CLI or API.
      </figcaption>
    </figure>
  )
}

// Where an app runs decides the address it uses (the Network page's table, drawn). The Cloud row is
// dashed until Cloud opens.
const routes: { icon: ReactNode; where: string; examples: string; address: string; soon?: boolean }[] = [
  {
    icon: <Laptop />,
    where: 'This computer',
    examples: 'Your scripts, Cline, Zed',
    address: '127.0.0.1:8787',
  },
  {
    icon: <Container />,
    where: 'Docker Desktop',
    examples: 'n8n, Open WebUI, LibreChat',
    address: 'host.docker.internal:8787',
  },
  {
    icon: <Container />,
    where: 'Docker on Linux',
    examples: 'With host networking',
    address: '127.0.0.1:8787',
  },
  {
    icon: <Wifi />,
    where: 'Another computer nearby',
    examples: 'On your network, with TLS',
    address: 'https://studio.local:8787',
  },
  {
    icon: <Cloud />,
    where: 'A cloud service',
    examples: 'n8n Cloud, Cursor',
    address: cloudOpen ? 'SubsRelay Cloud' : 'SubsRelay Cloud: coming soon',
    soon: !cloudOpen,
  },
]

export function NetworkMap() {
  return (
    <figure className="diagram">
      <div className="nm">
        <ul>
          {routes.map((r) => (
            <li key={r.where} className={r.soon ? 'soon' : undefined}>
              <span className="nm-from">
                <span className="dg-logo" aria-hidden="true">
                  {r.icon}
                </span>
                <span>
                  <strong>{r.where}</strong>
                  <small>{r.examples}</small>
                </span>
              </span>
              <span className="nm-wire">
                <code>{r.address}</code>
              </span>
            </li>
          ))}
        </ul>
        <div className="nm-hub">
          <div className="dg-chip">
            <img src="/brand/mark.svg" width="30" height="30" alt="" />
            <strong>SubsRelay</strong>
            <code>on your computer</code>
          </div>
        </div>
      </div>
      <figcaption>
        Each app uses the address for where it runs, followed by <code>/v1</code>.{' '}
        {dockerImage && (
          <>
            On Linux, an app in SubsRelay’s own Compose project can use <code>agenticid:8787</code>{' '}
            instead.{' '}
          </>
        )}
        Other computers need TLS and SubsRelay listening on the network; cloud services need SubsRelay Cloud.
      </figcaption>
    </figure>
  )
}

// The checks a chat request passes, in the order SubsRelay makes them (internal/server), with the
// error an app gets when one fails. The first failed check answers.
const checks: { name: string; passes: string; fails: string[] }[] = [
  {
    name: 'Address',
    passes: 'On the default address, the Host header is 127.0.0.1, localhost, [::1] or host.docker.internal.',
    fails: ['421 misdirected_request'],
  },
  { name: 'API key', passes: 'Known, enabled, not expired or revoked.', fails: ['401 invalid_api_key'] },
  {
    name: 'Request',
    passes: 'Valid JSON, a model that exists and that the key’s profile allows, and messages.',
    fails: ['400 invalid_request_error', '404 model_not_found', '403 permission_denied'],
  },
  {
    name: 'Session',
    passes: 'Agent models only: the session isn’t already running a turn.',
    fails: ['409 session_busy'],
  },
  {
    name: 'Account',
    passes: 'This computer is linked to a SubsRelay account.',
    fails: ['403 account_required'],
  },
  {
    name: 'Limits',
    passes: 'The key is under its profile’s runs per hour and runs at once.',
    fails: ['429 rate_limit_exceeded'],
  },
  {
    name: 'Provider',
    passes: 'The CLI or API is installed, signed in, within its plan and answers in time.',
    fails: ['429 rate_limit', '502 provider_error', '503 auth_error', '504 timeout'],
  },
]

export function RequestPath() {
  return (
    <figure className="diagram">
      <ol className="rp">
        {checks.map((c) => (
          <li key={c.name}>
            <span className="rp-text">
              <strong>{c.name}</strong>
              <small>{c.passes}</small>
            </span>
            <span className="rp-fails">
              {c.fails.map((f) => (
                <code key={f}>{f}</code>
              ))}
            </span>
          </li>
        ))}
        <li className="done">
          <span className="rp-text">
            <strong>Reply</strong>
            <small>The model’s answer, streamed or not.</small>
          </span>
          <span className="rp-fails">
            <code>200</code>
          </span>
        </li>
      </ol>
      <figcaption>
        The checks run in this order, and the first that fails answers. So a <code>401</code> means the
        address was fine but the key wasn’t.
      </figcaption>
    </figure>
  )
}
