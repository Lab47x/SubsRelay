// The integrations gallery: a tile for every guide, by category, with a category filter.
import { useState } from 'react'
import { base } from './getstarted'
import {
  integrationCategories,
  integrationPath,
  integrations,
  type IntegrationCategory,
} from './integrationList'
import { Callout, H2, Settings } from './kit'

export function Integrations() {
  const [shown, setShown] = useState<IntegrationCategory | 'all'>('all')
  const categories = integrationCategories.filter((c) => shown === 'all' || c.id === shown)
  return (
    <>
      <p className="lede">
        Anything that speaks the OpenAI Chat Completions API can use SubsRelay. Pick your app or library for a
        step-by-step guide.
      </p>
      <div className="chips" role="group" aria-label="Show integrations">
        {[{ id: 'all', label: 'All' } as const, ...integrationCategories].map((c) => (
          <button key={c.id} type="button" aria-pressed={shown === c.id} onClick={() => setShown(c.id)}>
            {c.label}
          </button>
        ))}
      </div>
      {categories.map((c) => (
        <section key={c.id}>
          <H2 id={c.id}>{c.label}</H2>
          <div className="tiles">
            {integrations
              .filter((i) => i.category === c.id)
              .map((i) => (
                <a key={i.slug} className="tile" href={integrationPath(i.slug)}>
                  <span className="tile-mark" aria-hidden="true">
                    {i.mark}
                  </span>
                  <span className="tile-text">
                    <strong>{i.name}</strong>
                    <span>{i.blurb}</span>
                  </span>
                  {'needsCloud' in i && <span className="tile-badge">Needs Cloud</span>}
                </a>
              ))}
          </div>
        </section>
      ))}
      <H2 id="other">Another app</H2>
      <p>
        Look for a setting called <strong>OpenAI-compatible</strong>, <strong>Custom endpoint</strong> or{' '}
        <strong>Base URL</strong>, and give it these three values:
      </p>
      <Settings
        rows={[
          ['Base URL', base, 'On the computer running SubsRelay'],
          ['API key', 'agid_sk_...', 'A key of its own, from agid keys create'],
          ['Model', 'claude-code/sonnet', 'Any ID from GET /v1/models'],
        ]}
      />
      <ul>
        <li>
          SubsRelay speaks Chat Completions only. If the app has a <strong>Responses API</strong> switch, turn
          it off.
        </li>
        <li>
          Some apps add <code>/chat/completions</code> to the base URL themselves; others want the full
          address. If every request gets a 404, try the other form.
        </li>
        <li>Apps that read the model list get it from SubsRelay. Otherwise, type the model ID.</li>
        <li>
          An app in Docker or on another computer needs another address. See{' '}
          <a href="/docs/network">Reach SubsRelay</a>.
        </li>
      </ul>
      <Callout kind="warning" title="Web pages can’t call SubsRelay directly">
        <p>
          SubsRelay sends no CORS headers, so a script running in a browser tab can’t reach it. Apps with
          their own server or desktop app work.
        </p>
      </Callout>
    </>
  )
}
