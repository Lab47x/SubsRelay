import { Docs } from './docs/Docs'
import type { DocPath } from './docs/registry'
import { Footer, Header } from './Marketing'

// A page of the documentation, served from its own host (docs.subsrelay.com) with the site's header
// and footer. main.tsx loads this module only on that host, so the site's pages don't carry the docs.
export function DocsPage({ path }: { path: DocPath }) {
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <Header path="docs" />
      <main id="main">
        <Docs path={path} />
      </main>
      <Footer />
    </>
  )
}
