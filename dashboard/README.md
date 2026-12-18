# SubsRelay local dashboard

The TypeScript interface for agid lives here. The Go package embeds the generated production files from `internal/dashboard/static/`. The dashboard uses the repository's existing `brand/` assets and relative `api/` routes. It has no CDN requests, analytics client, database connection or dependency on the marketing website.

## Try the isolated preview

Use Node 24 or later. From `dashboard/`, run the following command and open `preview/index.html` in a browser. An exported dashboard bundle may already include this file.

```sh
npm run preview
```

The **Simulated data** label identifies the isolated preview. Its fictional requests, linked account, keys, agent tests and settings live in memory. Reload to reset them. Do not enter real passwords. Documentation and account links open separate websites when clicked.

The preview supports direct links to `#overview`, `#usage`, `#logs`, `#providers`, `#keys`, `#settings` and `#start`. Press Ctrl+K or ⌘K for quick actions. On the activity chart, choose a provider to isolate it, then select it again to restore the total. Focus the graph and use the arrow keys to inspect daily totals.

## Production

From the project root, rebuild the static files and test the Go package.

```sh
cd dashboard
npm run embed
cd ..
go test ./internal/dashboard
```

Rebuild agid using the repository's usual Go build. With that build running locally, use `agid dashboard` on the same computer. It provides a sign-in link. The default dashboard is at `http://127.0.0.1:8787/dashboard/`. A password can be set in Settings.

The production bundle excludes the sample data module. Its requests use same-origin credentials and the dashboard header. The server enforces sessions, access, API key creation and all machine operations. The local UI does not send credentials, request metadata or model configuration to the account portal. The linking flow uses the approval address returned by the existing machine service. Keep the real dashboard local to the machine. Do not host it at the Cloud API address.

The build only needs Node. It assembles a single offline script using Node's TypeScript erasure, a single stylesheet and the HTML shell. `npm run build` writes a standalone production test bundle to `dist/`. The embedded version uses Go's existing shared brand route. To use a different checkout for local brand assets, set `BRAND_DIR` to its absolute brand path.

## Development and testing

Install the pinned development tools from this folder. The runtime has no npm dependencies.

```sh
npm ci
npx playwright install chromium
npm run check
npm run build
npm run preview
npm test
npm run screenshots
```

Set `CHROMIUM_PATH` to use an existing Chromium executable. The tests exercise dashboard flows, chart navigation, key actions, log inspection, exports, settings and mobile widths. They also load the production bundle using intercepted requests for sign-in, session expiry, CSP, empty states and error recovery. They never need a real agid session. The screenshot script only opens the simulated preview, blocks HTTP requests and saves 2× PNGs plus a manifest in `screenshots/`.

- Edit `src/` and run `npm run embed` before committing the source and the three generated Go assets together. The Dashboard workflow (`.github/workflows/dashboard.yml`) runs the type check and tests on pull requests that touch `dashboard/` or `internal/dashboard/static/`, and fails when the embedded files do not match the source.
- Add Lucide icon names as string literals. Run `npm run icons` when the icon list changes. The selected paths are checked in so ordinary builds stay offline.
- Use the shared brand tokens and [dashboard design guidance](design.md). Provider marks follow the portal illustrations, with the OpenRouter mark from Simple Icons (CC0). Lucide and Feather licensing is included in `LUCIDE-LICENSE.txt`. Font licenses ship in `brand/fonts/`.
- The simulator implements the same route shapes in `src/demo.ts`. For live integration checks use a disposable, locally running agid build. Confirm that a test provider responds, an app can make a request with a new test key, and the corresponding request appears in Logs. Rotate or revoke only that test key. Do not run uninstall or updates on a working installation as a test.
