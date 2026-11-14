# ModuRelay Integration

This directory vendors the source tree of
[`basketikun/infinite-canvas`](https://github.com/basketikun/infinite-canvas)
at commit `9cd3deacbcc598361807afc16c059a80dd18b6f9`
(official v0.20.0 plus subsequent main-branch documentation updates),
updated from `d213a74614e0e4bd8a26383d1e1e907249e9c61b` (v0.18.0).

The upstream project is licensed under the MIT License. Its original
[`LICENSE`](LICENSE) and copyright notice are retained unchanged.

The upstream README sponsorship advertisements and their eight dedicated
artwork files are omitted from this vendored copy. Application assets and
the original project attribution remain in place.

ModuRelay-specific changes are intentionally limited to the web application:

- build and route the React application below `/infinite-canvas/`;
- resolve runtime config, logo, and local plugin assets below that base path;
- provide navigation back to the ModuRelay console;
- share the ModuRelay language and light/dark preference;
- allow an authenticated user to explicitly reuse an available grouped API key
  or create a dedicated key after selecting one of the account's available
  groups, then store the selected key in Infinite Canvas's existing
  browser-local configuration;
- expose a canvas account center with the current user, balance, concurrency,
  available groups, and masked reusable keys without rendering full secrets;
- fetch third-party model lists through a narrow authenticated ModuRelay
  endpoint when the canvas is served below `/infinite-canvas/`;
- route cross-origin AI provider traffic through `/api/v1/canvas/upstream`,
  including image, text, video, audio, custom model-script, polling, and
  generated-media requests, while preserving standalone direct/local-proxy
  behavior and rejecting private-network targets;
- hand off navigation between the Vue console and React canvas through a
  text-free, reduced-motion-aware frosted-glass double-door transition;
- use the Ant Design 6 `Modal.styles.container` slot required by the locked
  dependency version so the vendored source passes TypeScript validation;
- preserve provider-specific JSON image/video profiles, controlled format
  fallback, cancellation, persisted video task recovery, shared-media cleanup,
  original-image export, and page lazy loading;
- apply the upstream ten-minute image timeout to local JSON image-edit
  profiles too, without automatically resubmitting a timed-out generation;
- keep the new image/text actions visible on keyboard focus and touch devices,
  and constrain the counter-scaled node panel to the viewport width.

The upstream pnpm metadata is retained with its source. ModuRelay continues
to install and build this application using the existing `web/bun.lock` and
Bun CI workflow; this synchronization does not upgrade its locked dependencies.
`bun run test` scopes unit discovery to `web/tests`; browser regressions run
separately with Playwright so Bun does not load the existing E2E specifications.

Local validation covers 22 unit regressions, 17 Chromium browser checks,
TypeScript, changed-file formatting, the `/infinite-canvas/` production build,
and the Vue integration checks. API regressions use simulated provider
responses. Live paid-provider requests, WebDAV synchronization, and production
deployment remain separate acceptance checks.

Infinite Canvas projects, assets, and API configuration remain browser-local
unless the upstream application explicitly synchronizes them. This
integration does not claim database-backed cloud synchronization.
