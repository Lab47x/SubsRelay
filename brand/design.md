# SubsRelay design guide

## Purpose

Make the path from a paid subscription or local model to a working app obvious. Show where the software runs, which part of the product a control affects and what information crosses a boundary. The most useful moment on the homepage is following a request across the diagram.

## Brand kit

This folder is the one source for the brand. The website and portal (`portal/`) and the agid dashboard (through `brand.go`) both use it. Use `mark.svg` as the symbol and favicon. Open `brand-kit.html` for the visual reference. Its two opposing paths form an S, representing a request and response. Use `wordmark.svg` for the horizontal lockup or pair the mark with live text on the web. Write SubsRelay as one word. Keep `agid` lowercase in monospace. Allow a quarter of the mark’s width as clear space, with a 20px minimum for interactive headers. Keep the mark upright and solid. The dark chip in the diagram is the only dimensional treatment of the mark.

`tokens.css` is the token source and the only file where a colour is written as a value. Everywhere else, use a token by name; the portal's tests fail on a raw colour. Use these core combinations consistently.

| Role | Value | Use |
| --- | --- | --- |
| Paper | #FCFBF8 | Warm page canvas |
| White | #FFFFFF | Raised controls and work surfaces |
| Ink | #1C1C1C | Primary text, secondary dark buttons, chip |
| Quiet | #626262 | Supporting text and metadata |
| Line | #E3E1DB | Rules and decorative connections |
| Signal | #FF591F | Mark, illustrated paths and large highlights |
| Action | #CE3905 | Filled primary controls |
| Success | #08744F | Confirmed actions and online text |
| Danger | #B02D24 | Errors and destructive confirmations |
| Focus | #226BC0 | Keyboard focus ring |

Beyond the core, `tokens.css` names the tints and shades the site already uses: warm neutrals, dark console surfaces, Signal washes with a deep orange for text on them, the primary button's gradient, status colours, shadow bases and a separate `--art-*` group for the homepage hardware illustration. Reuse one of these before adding a value. Write translucent colours as `color-mix(in srgb, var(--token) N%, transparent)`. Emails cannot read CSS variables, so `npm run brand` copies the hex tokens into `tokens.json` for them.

The website and portal have no dark palette. `tokens.css` also holds a dark set for the core colours, used only by the local dashboard, which sets `data-theme="auto"` on its `<html>` to follow the system setting. In it, Action keeps its fill so white button text stays readable, and links use `--action-text`. The portal's tests check AA contrast for both sets.

Use locally shipped DM Sans for UI and display (`fonts/`, loaded by `fonts.css`). Use IBM Plex Mono for commands, addresses, labels and numbers. Reserve italic Georgia for a short editorial emphasis in large marketing headings. Aim for 60–72px desktop hero type with tight tracking and 36–44px on phones. Use 16–19px body copy, at least 14px for controls and 11–13px for technical captions. Use sentence case, except for short technical labels.

## Layout and interaction

- Keep primary content within 1180px with fluid gutters starting at 20px. Use 4px increments, 8–16px within components, 24–32px between groups and 80–120px between marketing sections. Use generous whitespace around a single message. On smaller screens stack text before controls and arrange actions in reading order.
- Use subtle 1px rules, compact 9–12px control radii and 16px panels. Reserve depth for interactive controls and the hardware illustration. Faint dots and registration marks belong behind the flow diagram. Keep forms, legal text and tables on a quiet surface.
- Diagram order follows models → agid → apps. Route thin continuous lines between aligned ports. Animate short orange signals at staggered intervals. Preserve a useful static version for reduced motion. Keep labels legible and provide a text equivalent. Never imply these are live requests.
- Use one clear primary action per task. Descriptive labels beat generic continuations. Let users copy an exact command and acknowledge success only when the clipboard operation completes. Keep install instructions reachable without an account and make the account requirement clear before linking.
- Provide a visible focus ring, logical tab order, keyboard activation and explicit form labels. Target 44px or larger for touch actions. Keep normal text contrast at least 4.5 to 1. Announce async results with live regions. Never use a colored dot as the only status indicator. Respect reduced motion and page zoom.
- Portal screens prioritize actions and timestamps. Keep persistent navigation, a clear page heading and a visible account context. Stack machine rows on narrow screens. Provide empty, pending, error and success states. Use native dialogs for confirmations, with Escape and focus return. Disable duplicate submissions.
- Name the affected machine before removal or Cloud reassignment. Require fresh MFA at confirmation when enabled. Display when a move can take effect and keep the current machine visible until Go confirms the change. Distinguish requests from completed operations. Mark simulated data explicitly.
- Put provider sign-in, API key creation and prompt inspection exclusively in the machine-local dashboard. Never show a key or prompt in the portal, even as sample content. Identify demo addresses as examples, keep Cloud on a separate domain and use the portal host for account actions.

## Copy and review

Use precise verbs like “Install agid”, “Link this machine” and “Move Cloud address”. Explain consequences near the action. Say plainly that SubsRelay has no run limits and that provider usage limits still apply. Avoid unverified speed, savings, security and availability claims. Use technical language where it helps someone configure a tool.

Before merging, check 360px, 768px and 1440px layouts, keyboard operation, reduced motion, browser back, refresh, validation, pending operations, failure recovery and a long machine name. Run the type checks, tests and Worker build from `portal/README.md`.
