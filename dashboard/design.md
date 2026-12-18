# Local dashboard design

Follow the repository's [SubsRelay brand guide](../brand/design.md). The mark, type, spacing scale, theme script and colour tokens come from the shared brand directory.

## Information architecture

| Section | User goal | First interaction |
| --- | --- | --- |
| Get started | Connect an app | Complete any outstanding step, then verify a first request |
| Overview | Check recent activity and failures | Change period, select a provider or inspect a recent request |
| Usage | Attribute volume and cost | Switch between app keys and models, sort or export |
| Logs | Diagnose a request | Filter metadata and expand one request |
| Providers | Check readiness and find a model | Inspect a provider, send a test or copy a model ID |
| API keys | Give one app access | Create a scoped key or open an existing key's controls |
| Settings | Configure and secure this computer | Review one setting at a time and confirm changes |

Keep the local server, account, plan, endpoint copy control and selected section visible. Separate monitoring, configuration and help in navigation. At narrow widths, use the menu drawer and stack rows with their essential labels and actions first. Keep the full detail available through a button or drawer.

## Visual rules

- Use the warm Paper canvas, Panel for work surfaces, Ink for the selected section and Action for a single primary action. Use Signal for the main activity series. Reserve provider colours for identification. Pair status colours with text.
- Use DM Sans for labels and actions and IBM Plex Mono for values, addresses, timestamps and commands. Avoid truncating the only copy of a value. Provide a full copy action when space is limited.
- Give panels a 16px radius and controls a 9–12px radius. Use a 4px spacing rhythm, fine borders and restrained shadows. Keep the dot grid and animated paths in the setup illustration. The illustration explains routing independently of the usage data.
- Use a quiet grid and a zero baseline for the main graph. Show time range and units. Preserve real zeros and one-day periods. Label estimated API cost clearly and keep input and output token counts distinct.

## Behaviour

Use hash navigation, focus-visible rings, native dialogs, Escape, keyboard-accessible chart controls and explicit form labels. Respect reduced motion. Keep confirmations next to the affected key or setting. Explain the consequence before a destructive action and disable duplicate submissions. Provide loading, empty, error and recovery states. Keep failed requests to one compact row with technical detail behind disclosure.

Only show new API secrets once. Keep them out of URLs, storage, errors, screenshots and the account portal. Clipboard confirmations follow successful writes. Never use live captures as fixtures. Include the simulated-data label in every preview. Check the seven sections in both themes and at 360px, 768px and 1440px, including long model IDs and multiline upstream errors.
