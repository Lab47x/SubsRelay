// Pieces every integration guide shares: what to have ready, the three values an app asks for, and
// how to check the app's requests reach SubsRelay.
import type { ReactNode } from 'react'
import { base } from '../getstarted'
import { Callout, Settings, Terminal } from '../kit'

// The model the guides use in examples. Any ID from GET /v1/models works.
export const model = 'claude-code/sonnet'

export function Before({ keyName, children }: { keyName: string; children?: ReactNode }) {
  return (
    <Callout kind="note" title="Before you start">
      <ul>
        <li>
          SubsRelay is running on this computer: <code>agid serve</code>, or the{' '}
          <a href="/docs/service">background service</a>.
        </li>
        <li>
          You have a key for this app: <code>agid keys create --name {keyName}</code>. See{' '}
          <a href="/docs/keys">Keys and profiles</a>.
        </li>
        {children}
      </ul>
    </Callout>
  )
}

export function AppSettings({
  url = base,
  urlNote = 'On the computer running SubsRelay',
  modelNote = 'Any ID from GET /v1/models',
}: {
  url?: string
  urlNote?: string
  modelNote?: string
}) {
  return (
    <Settings
      rows={[
        ['Base URL', url, urlNote],
        ['API key', 'agid_sk_...', 'The key you created for this app'],
        ['Model', model, modelNote],
      ]}
    />
  )
}

// The request log is the quickest way to see that an app reached SubsRelay, and why it was refused.
export function CheckLogs({ app }: { app: string }) {
  return (
    <>
      <p>Send a message from {app}, then look at the request log:</p>
      <Terminal lines={[{ cmd: 'agid logs --limit 5' }]} />
      <p>
        Each request shows its key, model and status. Nothing there means {app} didn’t reach SubsRelay: check
        the base URL. For an error status, see <a href="/docs/troubleshooting">Troubleshooting</a>.
      </p>
    </>
  )
}

// Coding agents send many requests and their own tools; these notes apply to all of them.
export function AgentNotes({ app }: { app: string }) {
  return (
    <ul>
      <li>
        {app} sends its own tools, so SubsRelay turns off the CLI’s built-in tools for those runs and the
        model works through {app}’s tools only. See <a href="/docs/tools">Tool calling</a>.
      </li>
      <li>
        Agents send a lot of requests. If you see <code>429 rate_limit_exceeded</code>, give the key a profile
        with a higher <code>runs_per_hour</code>. See <a href="/docs/keys#profiles">Profiles</a>.
      </li>
      <li>
        Claude Code, Codex and Antigravity receive text only: images {app} attaches reach them as a note that
        an image was left out. Turn off image input for these models if {app} asks.
      </li>
    </ul>
  )
}
