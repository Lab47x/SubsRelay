// A static picture of where SubsRelay sits: your models on the left, the SubsRelay app on your
// computer in the middle, your apps on the right (design.md: models → agid → apps). It shows the
// parts, not live traffic, and reads as a list for screen readers.
import { Bot, CodeXml, Globe, KeyRound, LayoutDashboard, MessagesSquare, ShieldCheck } from 'lucide-react'
import type { ReactNode } from 'react'
import { Claude, Gemini, N8n, OpenAI, OpenCode, Ollama } from '../Flow'

const models: [ReactNode, string, string][] = [
  [<Claude />, 'Claude', 'Claude Code'],
  [<OpenAI />, 'ChatGPT', 'Codex or Sign in with ChatGPT'],
  [<Gemini />, 'Google', 'Antigravity'],
  [<Globe />, 'OpenRouter', 'Any hosted model'],
  [<Ollama />, 'Local models', 'Ollama, LM Studio'],
]
const apps: [ReactNode, string, string][] = [
  [<N8n />, 'n8n', 'Workflows and AI agents'],
  [<OpenCode />, 'Coding agents', 'OpenCode, Cline, Continue'],
  [<CodeXml />, 'Your code', 'OpenAI SDKs, LangChain'],
  [<MessagesSquare />, 'Chat apps', 'Open WebUI, LibreChat'],
]

function Column({ title, rows }: { title: string; rows: [ReactNode, string, string][] }) {
  return (
    <div className="dg-col">
      <div className="overline">{title}</div>
      <ul>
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

export function Architecture() {
  return (
    <figure className="diagram">
      <div className="dg">
        <Column title="Your models" rows={models} />
        <div className="dg-wire" aria-hidden="true" />
        <div className="dg-hub">
          <div className="overline">On your computer</div>
          <div className="dg-chip">
            <img src="/brand/mark.svg" width="34" height="34" alt="" />
            <strong>SubsRelay</strong>
            <code>127.0.0.1:8787/v1</code>
          </div>
          <ul>
            <li>
              <KeyRound size={15} aria-hidden="true" /> A key for each app
            </li>
            <li>
              <ShieldCheck size={15} aria-hidden="true" /> Profiles limit what it can do
            </li>
            <li>
              <LayoutDashboard size={15} aria-hidden="true" /> Local dashboard
            </li>
            <li>
              <Bot size={15} aria-hidden="true" /> Runs the official CLIs
            </li>
          </ul>
        </div>
        <div className="dg-wire" aria-hidden="true" />
        <Column title="Your apps" rows={apps} />
      </div>
      <figcaption>
        Your apps call one OpenAI-compatible address on your computer. SubsRelay checks the app’s key, then
        runs the request on the model you picked, through that provider’s own CLI or API.
      </figcaption>
    </figure>
  )
}
