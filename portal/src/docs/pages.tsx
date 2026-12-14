// Which component renders each documentation page.
import type { DocContent } from './Docs'
import { Account, Install, Overview, Quickstart } from './getstarted'
import { Integrations } from './integrations'

export const content: DocContent = {
  '/docs': Overview,
  '/docs/quickstart': Quickstart,
  '/install': Install,
  '/docs/account': Account,
  '/docs/integrations': Integrations,
}
